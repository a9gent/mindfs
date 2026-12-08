package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mindfs/server/internal/agent"
	agenttypes "mindfs/server/internal/agent/types"
	"mindfs/server/internal/api/usecase"
	"mindfs/server/internal/e2ee"
	"mindfs/server/internal/fs"
	"mindfs/server/internal/githubimport"
	"mindfs/server/internal/kanban"
	"mindfs/server/internal/session"
	"mindfs/server/internal/update"

	"github.com/gorilla/websocket"
)

const (
	wsPingInterval          = 30 * time.Second
	wsPongWait              = 2 * time.Minute
	wsProofQuery            = "e2ee_proof"
	wsTSQuery               = "e2ee_ts"
	wsCloseClientSuperseded = 4000

	sessionDoneSettleWindow = 50 * time.Millisecond
	sessionDoneMaxWait      = 2 * time.Second
)

var upgrader = websocket.Upgrader{}

// WSHandler manages JSON-RPC over WebSocket.
type WSHandler struct {
	AppContext      *AppContext
	fileOnce        sync.Once
	relatedFileOnce sync.Once
	proberOnce      sync.Once
	updateOnce      sync.Once
	githubOnce      sync.Once
	requestMu       sync.Mutex
	requests        map[string]time.Time
}

type StreamEvent struct {
	Type        string `json:"type"`
	Data        any    `json:"data,omitempty"`
	EventCursor string `json:"event_cursor,omitempty"`
}

type sessionMessageJob struct {
	RootID          string
	RuntimeRootPath string
	Key             string
	RequestID       string
	SessionType     string
	SessionName     string
	Shell           string
	TerminalCols    int
	User            PendingUserMessage
	ClientCtx       usecase.ClientContext
	ExcludeClientID string
	Queued          bool
}

type turnUpdateTracker struct {
	mu           sync.Mutex
	inFlight     int
	lastActivity time.Time
}

func newTurnUpdateTracker() *turnUpdateTracker {
	return &turnUpdateTracker{lastActivity: time.Now()}
}

func (t *turnUpdateTracker) Begin() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.inFlight++
	t.lastActivity = time.Now()
	t.mu.Unlock()
}

func (t *turnUpdateTracker) End() {
	if t == nil {
		return
	}
	t.mu.Lock()
	if t.inFlight > 0 {
		t.inFlight--
	}
	t.lastActivity = time.Now()
	t.mu.Unlock()
}

func (t *turnUpdateTracker) WaitIdle(ctx context.Context, settleWindow, maxWait time.Duration) bool {
	if t == nil {
		return true
	}
	if settleWindow <= 0 {
		settleWindow = 50 * time.Millisecond
	}
	if maxWait <= 0 {
		maxWait = 2 * time.Second
	}
	deadline := time.Now().Add(maxWait)
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	for {
		t.mu.Lock()
		inFlight := t.inFlight
		idleFor := time.Since(t.lastActivity)
		t.mu.Unlock()
		if inFlight == 0 && idleFor >= settleWindow {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}

// ServeHTTP upgrades the connection and processes JSON-RPC messages.
func (h *WSHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.fileOnce.Do(func() {
		if h.AppContext != nil {
			h.AppContext.AddFileChangeListener(h.broadcastFileChange)
			h.AppContext.AddFileChangeBatchListener(h.broadcastFileChangeBatch)
		}
	})
	h.relatedFileOnce.Do(func() {
		if h.AppContext != nil {
			h.AppContext.AddRelatedFileListener(h.broadcastRelatedFileChange)
		}
	})
	h.proberOnce.Do(func() {
		if h.AppContext != nil && h.AppContext.GetProber() != nil {
			h.AppContext.GetProber().AddListener(h.broadcastAgentStatusChange)
		}
	})
	h.updateOnce.Do(func() {
		if h.AppContext != nil && h.AppContext.GetUpdateService() != nil {
			h.AppContext.GetUpdateService().AddListener(h.broadcastAppUpdate)
		}
	})
	h.githubOnce.Do(func() {
		if h.AppContext != nil && h.AppContext.GetGitHubImportService() != nil {
			h.AppContext.GetGitHubImportService().AddListener(h.broadcastGitHubImport)
		}
	})
	clientID := strings.TrimSpace(r.URL.Query().Get("client_id"))
	if clientID == "" {
		http.Error(w, "client_id required", http.StatusBadRequest)
		return
	}
	if err := h.requireWSProof(r, clientID); err != nil {
		respondError(w, http.StatusUnauthorized, err)
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	log.Printf("[ws] connected client=%s remote=%s path=%s", clientID, r.RemoteAddr, r.URL.Path)
	if h.AppContext != nil {
		previous := h.AppContext.GetSessionStreamHub().RegisterClient(clientID, conn)
		if previous != nil {
			log.Printf("[ws] superseded client=%s remote=%s path=%s", clientID, r.RemoteAddr, r.URL.Path)
			_ = previous.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(wsCloseClientSuperseded, "client_superseded"),
				time.Now().Add(5*time.Second),
			)
			_ = previous.Close()
		}
		h.pushInitialAppUpdate(clientID)
		h.pushInitialGitHubImports(clientID)
	}
	defer func() {
		if h.AppContext != nil {
			h.AppContext.GetSessionStreamHub().UnregisterClient(clientID, conn)
		}
		log.Printf("[ws] disconnected client=%s remote=%s path=%s", clientID, r.RemoteAddr, r.URL.Path)
		conn.Close()
	}()

	conn.SetReadDeadline(time.Now().Add(wsPongWait))
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(wsPongWait))
		return nil
	})

	done := make(chan struct{})
	defer close(done)

	go func() {
		ticker := time.NewTicker(wsPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second)); err != nil {
					_ = conn.Close()
					return
				}
			case <-done:
				return
			}
		}
	}()

	for {
		_, message, err := conn.ReadMessage()
		if err != nil {
			if closeErr, ok := err.(*websocket.CloseError); ok {
				log.Printf("[ws] read.closed client=%s remote=%s path=%s code=%d text=%q", clientID, r.RemoteAddr, r.URL.Path, closeErr.Code, closeErr.Text)
			} else {
				log.Printf("[ws] read.error client=%s remote=%s path=%s err=%v", clientID, r.RemoteAddr, r.URL.Path, err)
			}
			return
		}
		if e2eeManager := h.AppContext.GetE2EEManager(); e2eeManager != nil && e2eeManager.Enabled() {
			sess, err := e2eeManager.SessionForClient(clientID)
			if err != nil {
				h.sendE2EEError(conn, "", err.Error())
				continue
			}
			var envelope e2ee.CipherEnvelope
			if err := json.Unmarshal(message, &envelope); err != nil {
				h.sendE2EEError(conn, "", "e2ee_session_missing")
				continue
			}
			message, err = e2ee.DecryptBytes(sess.Key, &envelope)
			if err != nil {
				h.sendE2EEError(conn, "", "e2ee_proof_invalid")
				continue
			}
		}
		var req WSRequest
		if err := json.Unmarshal(message, &req); err != nil {
			h.sendWSError(conn, clientID, "", "invalid_request", "invalid request")
			continue
		}
		h.handleWSRequest(r.Context(), conn, clientID, req)
	}
}

func (h *WSHandler) requireWSProof(r *http.Request, clientID string) error {
	if h == nil || h.AppContext == nil {
		return nil
	}
	manager := h.AppContext.GetE2EEManager()
	if manager == nil || !manager.Enabled() {
		return nil
	}
	ts := strings.TrimSpace(r.URL.Query().Get(wsTSQuery))
	proof := strings.TrimSpace(r.URL.Query().Get(wsProofQuery))
	if clientID == "" || ts == "" || proof == "" {
		return errInvalidRequest("e2ee_proof_required")
	}
	sess, err := manager.SessionForClient(clientID)
	if err != nil {
		return errInvalidRequest(err.Error())
	}
	timestamp, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return errInvalidRequest("invalid_e2ee_ts")
	}
	now := time.Now().UTC()
	if timestamp.Before(now.Add(-requestProofMaxSkew)) || timestamp.After(now.Add(requestProofMaxSkew)) {
		return errInvalidRequest("e2ee_proof_expired")
	}
	expected := e2ee.BuildRequestProof(sess.Key, r.Method, wsProofPath(r), ts, clientID)
	if !e2ee.VerifyProof(expected, proof) {
		return errInvalidRequest("e2ee_proof_invalid")
	}
	return nil
}

func wsProofPath(r *http.Request) string {
	if r == nil || r.URL == nil {
		return ""
	}
	next := *r.URL
	query := cloneQuery(next.Query())
	query.Del(wsTSQuery)
	query.Del(wsProofQuery)
	next.RawQuery = query.Encode()
	if next.RawQuery == "" {
		return next.Path
	}
	return next.Path + "?" + next.RawQuery
}

func cloneQuery(values url.Values) url.Values {
	next := make(url.Values, len(values))
	for key, value := range values {
		next[key] = append([]string(nil), value...)
	}
	return next
}

func (h *WSHandler) broadcastFileChange(change fs.FileChangeEvent) {
	resp := WSResponse{
		Type: "file.changed",
		Payload: map[string]any{
			"root_id": change.RootID,
			"path":    change.Path,
			"op":      change.Op,
			"is_dir":  change.IsDir,
		},
	}
	h.broadcastWS(resp)
}

func (h *WSHandler) broadcastFileChangeBatch(change fs.FileChangeBatchEvent) {
	events := make([]map[string]any, 0, len(change.Events))
	for _, event := range change.Events {
		events = append(events, map[string]any{
			"path":   event.Path,
			"op":     event.Op,
			"is_dir": event.IsDir,
		})
	}
	resp := WSResponse{
		Type: "file.changed.batch",
		Payload: map[string]any{
			"root_id": change.RootID,
			"paths":   change.Paths,
			"dirs":    change.Dirs,
			"events":  events,
		},
	}
	h.broadcastWS(resp)
}

func (h *WSHandler) broadcastRelatedFileChange(change fs.RelatedFileEvent) {
	payload := map[string]any{
		"root_id":     change.RootID,
		"session_key": change.SessionKey,
		"path":        change.Path,
	}
	resp := WSResponse{
		Type:    "session.related_files.updated",
		Payload: payload,
	}
	if change.RelatedWorktree != nil {
		payload["related_worktree"] = map[string]any{
			"root_id": change.RootID,
			"path":    change.RelatedWorktree.Path,
			"branch":  change.RelatedWorktree.Branch,
			"head":    change.RelatedWorktree.Head,
			"current": change.RelatedWorktree.Current,
		}
	}
	h.broadcastWS(resp)
}

func (h *WSHandler) broadcastSessionMetaUpdated(rootID string, sess *session.Session) {
	if sess == nil {
		h.broadcastWS(WSResponse{Type: "session.meta.updated"})
		return
	}
	resp := WSResponse{
		Type: "session.meta.updated",
		Payload: map[string]any{
			"root_id": rootID,
			"session": map[string]any{
				"key":                 sess.Key,
				"type":                sess.Type,
				"parent_session_key":  sess.ParentSessionKey,
				"parent_tool_call_id": sess.ParentToolCallID,
				"source":              sess.Source,
				"task_id":             sess.TaskID,
				"name":                sess.Name,
				"model":               sess.Model,
				"mode":                session.InferModeFromSession(sess),
				"effort":              session.InferEffortFromSession(sess),
				"fast_service":        session.InferFastServiceFromSession(sess),
				"plan_mode":           sess.PlanMode,
				"related_worktree":    sess.RelatedWorktree,
				"pinned_at":           sess.PinnedAt,
				"updated_at":          sess.UpdatedAt,
			},
		},
	}
	h.broadcastWS(resp)
}

func (h *WSHandler) broadcastAgentStatusChange(status agent.Status) {
	status = applyAgentAPIProviderCapabilities([]agent.Status{status})[0]
	resp := WSResponse{
		Type: "agent.status.changed",
		Payload: map[string]any{
			"name":                             status.Name,
			"protocol":                         status.Protocol,
			"installed":                        status.Installed,
			"available":                        status.Available,
			"version":                          status.Version,
			"error":                            status.Error,
			"last_probe":                       status.LastProbe,
			"current_model_id":                 status.CurrentModelID,
			"current_mode_id":                  status.CurrentModeID,
			"default_model_id":                 status.DefaultModelID,
			"default_effort":                   status.DefaultEffort,
			"default_fast_service":             status.DefaultFastService,
			"supports_api_provider_switch":     status.SupportsAPIProviderSwitch,
			"supported_api_provider_protocols": status.SupportedAPIProviderProtocols,
			"supports_fast_service":            status.SupportsFastService,
			"efforts":                          status.Efforts,
			"models":                           status.Models,
			"modes":                            status.Modes,
			"models_error":                     status.ModelsError,
			"modes_error":                      status.ModesError,
			"commands":                         status.Commands,
			"commands_error":                   status.CommandsError,
		},
	}
	h.broadcastWS(resp)
}

func (h *WSHandler) broadcastWS(resp WSResponse) {
	if h.AppContext == nil {
		return
	}
	h.AppContext.GetSessionStreamHub().BroadcastAll(resp)
}

func (h *WSHandler) broadcastAppUpdate(status update.Status) {
	resp := WSResponse{
		Type:    "app.update",
		Payload: map[string]any{"state": status},
	}
	h.broadcastWS(resp)
}

func (h *WSHandler) pushInitialAppUpdate(clientID string) {
	if h.AppContext == nil || h.AppContext.GetUpdateService() == nil {
		return
	}
	h.AppContext.GetSessionStreamHub().SendToClient(clientID, WSResponse{
		Type:    "app.update",
		Payload: map[string]any{"state": h.AppContext.GetUpdateService().GetStatus()},
	})
}

func (h *WSHandler) broadcastGitHubImport(status githubimport.Status) {
	resp := WSResponse{
		Type:    "github.import",
		Payload: map[string]any{"status": status},
	}
	h.broadcastWS(resp)
}

func (h *WSHandler) pushInitialGitHubImports(clientID string) {
	if h.AppContext == nil || h.AppContext.GetGitHubImportService() == nil {
		return
	}
	for _, status := range h.AppContext.GetGitHubImportService().ActiveStatuses() {
		h.AppContext.GetSessionStreamHub().SendToClient(clientID, WSResponse{
			Type:    "github.import",
			Payload: map[string]any{"status": status},
		})
	}
}

func (h *WSHandler) handleWSRequest(ctx context.Context, conn *websocket.Conn, clientID string, req WSRequest) {
	switch req.Type {
	case "ping":
		h.handleWSPing(conn, clientID, req)
	case "session.message":
		go h.handleSessionMessage(ctx, conn, clientID, req)
	case "session.slash_command.run":
		go h.handleSessionSlashCommandRun(ctx, conn, clientID, req)
	case "session.plan_mode.set":
		h.handleSessionPlanModeSet(ctx, conn, clientID, req)
	case "session.answer_question":
		go h.handleSessionAnswerQuestion(ctx, conn, clientID, req)
	case "session.ready":
		go h.handleSessionReady(clientID, req)
	case "session.cancel":
		h.handleSessionCancel(ctx, conn, clientID, req)
	case "session.queue.remove":
		h.handleSessionQueueRemove(ctx, conn, clientID, req)
	case "session.queue.update":
		h.handleSessionQueueUpdate(ctx, conn, clientID, req)
	case "session.queue.send_now":
		h.handleSessionQueueSendNow(ctx, conn, clientID, req)
	default:
		h.sendWSError(conn, clientID, req.ID, "method_not_found", "method not found")
	}
}

func (h *WSHandler) handleSessionAnswerQuestion(ctx context.Context, conn *websocket.Conn, clientID string, req WSRequest) {
	rootID := getString(req.Payload, "root_id")
	key := getString(req.Payload, "session_key")
	agentName := getString(req.Payload, "agent")
	toolUseID := getString(req.Payload, "tool_use_id")
	if key == "" || toolUseID == "" {
		h.sendWSError(conn, clientID, req.ID, "invalid_request", "session_key and tool_use_id required")
		return
	}
	answers := parseStringMap(req.Payload["answers"])
	if len(answers) == 0 {
		h.sendWSError(conn, clientID, req.ID, "invalid_request", "answers required")
		return
	}
	manager, err := h.AppContext.GetSessionManager(rootID)
	if err != nil {
		h.sendWSError(conn, clientID, req.ID, "session.answer_question_failed", err.Error())
		return
	}
	current, err := manager.Get(ctx, key, 0)
	if err != nil {
		h.sendWSError(conn, clientID, req.ID, "session.answer_question_failed", err.Error())
		return
	}
	if agentName == "" {
		agentName = strings.TrimSpace(session.InferAgentFromSession(current))
	}
	userTimestamp := time.Now().UTC()
	asyncAnswer := false
	uc := &usecase.Service{Registry: h.AppContext}
	if err := uc.AnswerQuestion(ctx, usecase.AnswerQuestionInput{
		RootID:     rootID,
		SessionKey: key,
		Agent:      agentName,
		ToolUseID:  toolUseID,
		Answers:    answers,
		OnStart: func(content string, start usecase.MessageStart) {
			asyncAnswer = true
			h.AppContext.BroadcastSessionUserMessageAt(
				rootID,
				key,
				current.Type,
				current.Name,
				agentName,
				start.Model,
				start.Mode,
				start.Effort,
				start.FastService,
				current.PlanMode,
				content,
				userTimestamp,
				start.BaseExchangeSeq,
			)
		},
		OnUpdate: func(update agenttypes.Event) {
			h.AppContext.BroadcastSessionUpdate(rootID, key, update)
		},
	}); err != nil {
		h.AppContext.BroadcastSessionError(rootID, key, err.Error())
		h.sendWSError(conn, clientID, req.ID, "session.answer_question_failed", err.Error())
		return
	}
	if asyncAnswer {
		if toolCall, getErr := manager.GetFullToolCall(ctx, key, toolUseID); getErr == nil {
			h.AppContext.BroadcastSessionUpdate(rootID, key, agenttypes.Event{
				Type: agenttypes.EventTypeToolUpdate,
				Data: *toolCall,
			})
		}
		h.AppContext.BroadcastSessionDone(rootID, key, req.ID)
	} else if current != nil && strings.TrimSpace(current.TaskID) != "" {
		if svc, svcErr := h.AppContext.GetKanbanService(); svcErr == nil {
			value := false
			if _, clearErr := svc.UpdateTaskAuxFlags(ctx, rootID, current.TaskID, kanban.TaskAuxFlagsPatch{AskUserWaiting: &value}, "aux_ask_user_answered"); clearErr != nil {
				log.Printf("[kanban] ask_user.answered.flag_clear.error root=%s task=%s session=%s err=%v", rootID, current.TaskID, key, clearErr)
			}
		}
	}
	_ = h.writeWSJSON(clientID, conn, WSResponse{
		ID:      req.ID,
		Type:    "session.answer_question.accepted",
		Payload: map[string]any{"root_id": rootID, "session_key": key, "tool_use_id": toolUseID},
	})
}

func (h *WSHandler) handleWSPing(conn *websocket.Conn, clientID string, req WSRequest) {
	resp := WSResponse{
		ID:      req.ID,
		Type:    "pong",
		Payload: map[string]any{"ts": time.Now().UTC().Format(time.RFC3339Nano)},
	}
	_ = h.writeWSJSON(clientID, conn, resp)
}

func (h *WSHandler) handleSessionMessage(ctx context.Context, conn *websocket.Conn, clientID string, req WSRequest) {
	rootID := getString(req.Payload, "root_id")
	key := getString(req.Payload, "session_key")
	requestID := strings.TrimSpace(req.ID)
	content := getString(req.Payload, "content")
	planRequested, strippedContent := parsePlanMessage(content)
	if planRequested {
		content = strippedContent
	}
	planMode := planRequested
	sessionType := getString(req.Payload, "type")
	agentName := getString(req.Payload, "agent")
	model := getString(req.Payload, "model")
	agentMode := getString(req.Payload, "agent_mode")
	effort := getString(req.Payload, "effort")
	fastService := normalizeFastServiceValue(getString(req.Payload, "fast_service"))
	shell := getString(req.Payload, "shell")
	terminalCols := getInt(req.Payload, "terminal_cols")
	createWorktree := getBool(req.Payload, "create_worktree")
	worktreeBranchMode := getString(req.Payload, "worktree_branch_mode")
	worktreeBranch := getString(req.Payload, "worktree_branch")
	if content == "" || sessionType == "" || (agentName == "" && sessionType != session.TypeCommand) {
		h.sendWSError(conn, clientID, req.ID, "invalid_request", "content, type and agent required")
		return
	}

	uc := &usecase.Service{Registry: h.AppContext}
	streamHub := h.AppContext.GetSessionStreamHub()
	userTimestamp := time.Now().UTC()
	if requestID != "" {
		reservedAt, reserved := h.reserveClientRequest(requestID)
		userTimestamp = reservedAt
		if !reserved {
			h.sendWSAcceptedAt(conn, clientID, requestID, rootID, key, userTimestamp)
			return
		}
	}
	sessionName := ""
	runtimeRootPath := ""
	if key == "" {
		sessionName = usecase.BuildFallbackSessionName(content)
		sessionSource := ""
		if createWorktree && sessionType != session.TypeCommand {
			sessionSource = "worktree"
		}
		created, err := uc.CreateSession(ctx, usecase.CreateSessionInput{
			RootID: rootID,
			Input: session.CreateInput{
				Type:     sessionType,
				Source:   sessionSource,
				Agent:    agentName,
				Model:    model,
				Shell:    shell,
				PlanMode: planRequested,
				Name:     sessionName,
			},
		})
		if err != nil {
			h.sendWSError(conn, clientID, req.ID, "session.create_failed", err.Error())
			return
		}
		key = created.Key
		if createWorktree && sessionType != session.TypeCommand {
			wt, worktreeErr := h.AppContext.CreateSessionWorktree(ctx, rootID, worktreeBranchMode, worktreeBranch)
			if worktreeErr != nil {
				if manager, managerErr := h.AppContext.GetSessionManager(rootID); managerErr == nil {
					_ = manager.Delete(ctx, created.Key)
				}
				h.sendWSError(conn, clientID, req.ID, "session.create_failed", worktreeErr.Error())
				return
			}
			runtimeRootPath = wt.Path
			if manager, managerErr := h.AppContext.GetSessionManager(rootID); managerErr == nil {
				branch := worktreeBranch
				head := ""
				if root, rootErr := h.AppContext.GetRoot(rootID); rootErr == nil {
					if match, ok := resolveRelatedWorktree(ctx, root, wt.Path); ok {
						branch = match.Branch
						head = match.Head
					}
				}
				if _, recordErr := manager.RecordRelatedWorktree(ctx, created.Key, rootID, wt.Path, branch, head); recordErr != nil {
					h.sendWSError(conn, clientID, req.ID, "session.create_failed", recordErr.Error())
					return
				}
				if updated, getErr := manager.Get(ctx, created.Key, 0); getErr == nil && updated != nil {
					created = updated
				}
			}
		}
		h.broadcastSessionMetaUpdated(rootID, created)
		if sessionType != session.TypeCommand {
			go func(rootID, sessionKey, agentName, firstMessage string) {
				updated, err := uc.SuggestSessionName(context.Background(), usecase.SuggestSessionNameInput{
					RootID:       rootID,
					SessionKey:   sessionKey,
					Agent:        agentName,
					FirstMessage: firstMessage,
				})
				if err != nil {
					log.Printf("[session-name] async.error root=%s session=%s agent=%s err=%v", rootID, sessionKey, agentName, err)
					return
				}
				if updated == nil {
					return
				}
				if h.AppContext == nil {
					return
				}
				log.Printf("[session-name] async.broadcast root=%s session=%s name=%q", rootID, sessionKey, updated.Name)
				h.broadcastSessionMetaUpdated(rootID, updated)
			}(rootID, key, agentName, content)
		}
	} else if current, err := uc.GetSession(ctx, usecase.GetSessionInput{RootID: rootID, Key: key}); err == nil && current != nil {
		sessionName = current.Name
		planMode = current.PlanMode
		runtimeRootPath = sessionRuntimeRootPath(current)
		if planRequested && !current.PlanMode {
			if manager, managerErr := h.AppContext.GetSessionManager(rootID); managerErr == nil {
				if updateErr := manager.UpdatePlanMode(ctx, current, true); updateErr != nil {
					h.sendWSError(conn, clientID, req.ID, "session.plan_mode_failed", updateErr.Error())
					return
				}
				h.switchSessionRuntimePlanMode(ctx, key, current, true)
				updated, getErr := manager.Get(ctx, key, 0)
				if getErr == nil && updated != nil {
					current = updated
					planMode = updated.PlanMode
					h.broadcastSessionMetaUpdated(rootID, updated)
				}
			} else {
				h.sendWSError(conn, clientID, req.ID, "session.plan_mode_failed", managerErr.Error())
				return
			}
		}
	}
	if requestID != "" {
		h.sendWSAcceptedAt(conn, clientID, requestID, rootID, key, userTimestamp)
	}
	if h.AppContext != nil {
		streamHub.BindSessionClient(key, clientID)
	}
	clientCtx := parseClientContext(req.Payload, rootID)
	userMessage := PendingUserMessage{
		Agent:       agentName,
		Model:       model,
		Mode:        agentMode,
		Effort:      effort,
		FastService: fastService,
		PlanMode:    planMode,
		Content:     content,
		Timestamp:   userTimestamp,
	}
	job := sessionMessageJob{
		RootID:          rootID,
		RuntimeRootPath: runtimeRootPath,
		Key:             key,
		RequestID:       requestID,
		SessionType:     sessionType,
		SessionName:     sessionName,
		Shell:           shell,
		TerminalCols:    terminalCols,
		User:            userMessage,
		ClientCtx:       clientCtx,
		ExcludeClientID: clientID,
	}
	h.submitSessionMessage(job)
}

// Both transports use the same queue and execution lifecycle. The HTTP request
// context must not cancel the agent turn when the accepted response is sent.
func (h *WSHandler) submitSessionMessage(job sessionMessageJob) bool {
	streamHub := h.AppContext.GetSessionStreamHub()
	if job.SessionType != session.TypeCommand {
		queue, queued := streamHub.reserveOrQueueSessionMessage(job.RootID, job.Key, job.SessionName, QueuedUserMessage{
			ID: job.RequestID, PendingUserMessage: job.User, ClientCtx: job.ClientCtx,
		})
		if queued {
			streamHub.BroadcastSessionQueueUpdated(job.RootID, job.Key, queue)
			return true
		}
	}
	if queue, changed := streamHub.UnfreezeQueuedSessionMessages(job.Key); changed {
		streamHub.BroadcastSessionQueueUpdated(job.RootID, job.Key, queue)
	}
	go h.runSessionMessage(job)
	return false
}

func (h *WSHandler) handleSessionSlashCommandRun(ctx context.Context, conn *websocket.Conn, clientID string, req WSRequest) {
	rootID := getString(req.Payload, "root_id")
	key := getString(req.Payload, "session_key")
	requestID := strings.TrimSpace(req.ID)
	agentName := getString(req.Payload, "agent")
	model := getString(req.Payload, "model")
	agentMode := getString(req.Payload, "agent_mode")
	effort := getString(req.Payload, "effort")
	fastService := normalizeFastServiceValue(getString(req.Payload, "fast_service"))
	command := strings.TrimSpace(getString(req.Payload, "command"))
	normalizedCommand := strings.TrimPrefix(strings.ToLower(command), "/")
	if rootID == "" || agentName == "" || normalizedCommand == "" {
		h.sendWSError(conn, clientID, req.ID, "invalid_request", "root_id, agent and command required")
		return
	}
	if key == "" {
		if requestID != "" {
			key = "transient-" + requestID
		} else {
			key = "transient-" + normalizedCommand + "-" + strconv.FormatInt(time.Now().UnixNano(), 10)
		}
	}
	if agentName != "codex" || (normalizedCommand != "status" && normalizedCommand != "login") {
		h.sendWSError(conn, clientID, req.ID, "unsupported_slash_command", "only codex /status and /login are supported")
		return
	}
	if requestID != "" {
		_, reserved := h.reserveClientRequest(requestID)
		if !reserved {
			h.sendWSAccepted(conn, clientID, requestID, rootID, key)
			return
		}
		h.sendWSAccepted(conn, clientID, requestID, rootID, key)
	}
	if h.AppContext != nil {
		h.AppContext.GetSessionStreamHub().BindSessionClient(key, clientID)
	}

	uc := &usecase.Service{Registry: h.AppContext}
	msgCtx, cancel := h.sessionMessageContext()
	defer cancel()
	updateTracker := newTurnUpdateTracker()
	err := uc.RunTransientSlashCommand(msgCtx, usecase.RunTransientSlashCommandInput{
		RootID:      rootID,
		Key:         key,
		Agent:       agentName,
		Model:       model,
		Mode:        agentMode,
		Effort:      effort,
		FastService: fastService,
		Command:     normalizedCommand,
		OnUpdate: func(update agenttypes.Event) {
			updateTracker.Begin()
			defer updateTracker.End()
			event := updateToEvent(update)
			if event == nil {
				return
			}
			_ = h.writeWSJSON(clientID, conn, buildSlashCommandStreamResponse(rootID, key, normalizedCommand, requestID, event))
		},
	})
	if err != nil {
		log.Printf("[ws] session.slash_command.error root=%s session=%s command=%s request=%s err=%v", rootID, key, normalizedCommand, requestID, err)
		event := &StreamEvent{
			Type: "error",
			Data: map[string]string{"message": normalizeAgentErrorMessage(err)},
		}
		_ = h.writeWSJSON(clientID, conn, buildSlashCommandStreamResponse(rootID, key, normalizedCommand, requestID, event))
	}
	if ok := updateTracker.WaitIdle(msgCtx, sessionDoneSettleWindow, sessionDoneMaxWait); !ok {
		log.Printf("[ws] session.slash_command.done.wait_timeout root=%s session=%s command=%s request=%s", rootID, key, normalizedCommand, requestID)
	}
	_ = h.writeWSJSON(clientID, conn, buildSlashCommandDoneResponse(rootID, key, normalizedCommand, requestID))
}

func (h *WSHandler) handleSessionPlanModeSet(ctx context.Context, conn *websocket.Conn, clientID string, req WSRequest) {
	rootID := getString(req.Payload, "root_id")
	key := getString(req.Payload, "session_key")
	requestID := strings.TrimSpace(req.ID)
	enabled := getBool(req.Payload, "enabled")
	if rootID == "" || key == "" {
		h.sendWSError(conn, clientID, req.ID, "invalid_request", "root_id and session_key required")
		return
	}
	manager, err := h.AppContext.GetSessionManager(rootID)
	if err != nil {
		h.sendWSError(conn, clientID, req.ID, "session.plan_mode_failed", err.Error())
		return
	}
	current, err := manager.Get(ctx, key, 0)
	if err != nil {
		h.sendWSError(conn, clientID, req.ID, "session.plan_mode_failed", err.Error())
		return
	}
	previous := current.PlanMode
	if err := manager.UpdatePlanMode(ctx, current, enabled); err != nil {
		h.sendWSError(conn, clientID, req.ID, "session.plan_mode_failed", err.Error())
		return
	}
	if previous != enabled {
		h.switchSessionRuntimePlanMode(ctx, key, current, enabled)
	}
	updated, err := manager.Get(ctx, key, 0)
	if err != nil {
		h.sendWSError(conn, clientID, req.ID, "session.plan_mode_failed", err.Error())
		return
	}
	h.sendWSAccepted(conn, clientID, requestID, rootID, key)
	h.broadcastSessionMetaUpdated(rootID, updated)
	_ = h.writeWSJSON(clientID, conn, buildSessionDoneResponse(rootID, key, requestID, false))
}

func wsAgentPoolSessionKey(sessionKey, agentName string) string {
	sessionKey = strings.TrimSpace(sessionKey)
	if sessionKey == "" {
		return ""
	}
	agentName = strings.TrimSpace(agentName)
	if agentName == "" {
		return sessionKey
	}
	return strings.ToLower(agentName) + "-" + sessionKey
}

func (h *WSHandler) switchSessionRuntimePlanMode(ctx context.Context, key string, current *session.Session, enabled bool) {
	if h == nil || h.AppContext == nil || current == nil {
		return
	}
	pool := h.AppContext.GetAgentPool()
	if pool == nil {
		return
	}
	agentName := session.InferAgentFromSession(current)
	if runtime, ok := pool.Get(wsAgentPoolSessionKey(key, agentName)); ok {
		if err := runtime.SetPlanMode(ctx, enabled); err != nil {
			log.Printf("[session/plan] runtime.switch.error session=%s agent=%s plan_mode=%t err=%v", key, agentName, enabled, err)
		}
	}
}

func (h *WSHandler) runSessionMessage(job sessionMessageJob) {
	h.AppContext.GetSessionStreamHub().trackSessionJob(job.Key, 1)
	defer h.AppContext.GetSessionStreamHub().trackSessionJob(job.Key, -1)
	rootID := job.RootID
	key := job.Key
	requestID := strings.TrimSpace(job.RequestID)
	uc := &usecase.Service{Registry: h.AppContext}
	streamHub := h.AppContext.GetSessionStreamHub()
	msgCtx, cancel := h.sessionMessageContext()
	defer cancel()
	updateTracker := newTurnUpdateTracker()
	subTrackers := map[string]*turnUpdateTracker{}
	var acceptUpdates atomic.Bool
	acceptUpdates.Store(true)
	var subTrackersMu sync.Mutex
	subTrackerFor := func(sessionKey string) *turnUpdateTracker {
		subTrackersMu.Lock()
		defer subTrackersMu.Unlock()
		tracker := subTrackers[sessionKey]
		if tracker == nil {
			tracker = newTurnUpdateTracker()
			subTrackers[sessionKey] = tracker
		}
		return tracker
	}

	err := uc.SendMessage(msgCtx, usecase.SendMessageInput{
		RootID:          rootID,
		RuntimeRootPath: job.RuntimeRootPath,
		Key:             key,
		Agent:           job.User.Agent,
		Model:           job.User.Model,
		Mode:            job.User.Mode,
		Effort:          job.User.Effort,
		FastService:     job.User.FastService,
		PlanMode:        &job.User.PlanMode,
		Shell:           job.Shell,
		TerminalCols:    job.TerminalCols,
		Content:         job.User.Content,
		UserTimestamp:   job.User.Timestamp,
		ClientCtx:       job.ClientCtx,
		OnStart: func(start usecase.MessageStart) {
			h.AppContext.ClearTaskAuxFlagsForSession(rootID, key)
			streamHub.BroadcastSessionUserMessageAt(rootID, key, job.SessionType, job.SessionName, job.User.Agent, start.Model, start.Mode, start.Effort, start.FastService, job.User.PlanMode, job.User.Content, job.User.Timestamp, job.ExcludeClientID, job.Queued, start.BaseExchangeSeq)
		},
		OnUpdate: func(update agenttypes.Event) {
			updateTracker.Begin()
			defer updateTracker.End()
			if !acceptUpdates.Load() {
				return
			}
			if updateToEvent(update) == nil {
				return
			}
			h.AppContext.BroadcastSessionUpdate(rootID, key, update)
		},
		OnAgentDefaultsChanged: func(agentName string) {
			h.AppContext.BroadcastAgentStatusChanged(agentName)
		},
		OnSubSessionCreated: func(created *session.Session) {
			h.broadcastSessionMetaUpdated(rootID, created)
			if created != nil {
				streamHub.SetPendingReply(rootID, created.Key, created.Name)
			}
		},
		OnSubSessionUpdate: func(sessionKey string, update agenttypes.Event) {
			if !acceptUpdates.Load() {
				return
			}
			tracker := subTrackerFor(sessionKey)
			tracker.Begin()
			if updateToEvent(update) == nil {
				tracker.End()
				return
			}
			h.AppContext.BroadcastSessionUpdate(rootID, sessionKey, update)
			if update.Type == agenttypes.EventTypeMessageDone {
				tracker.End()
				if ok := tracker.WaitIdle(msgCtx, sessionDoneSettleWindow, sessionDoneMaxWait); !ok {
					log.Printf("[ws] sub-session.done.wait_timeout root=%s session=%s", rootID, sessionKey)
				}
				h.AppContext.BroadcastSessionDone(rootID, sessionKey, "")
				return
			}
			tracker.End()
		},
	})
	acceptUpdates.Store(false)
	if err != nil {
		log.Printf("[ws] session.message.error root=%s session=%s request=%s err=%v", rootID, key, requestID, err)
		h.AppContext.BroadcastSessionError(rootID, key, err.Error())
	}
	if ok := updateTracker.WaitIdle(msgCtx, sessionDoneSettleWindow, sessionDoneMaxWait); !ok {
		log.Printf("[ws] session.done.wait_timeout root=%s session=%s request=%s", rootID, key, requestID)
	}
	log.Printf("[ws] session.done root=%s session=%s request=%s", rootID, key, requestID)
	h.AppContext.BroadcastSessionDone(rootID, key, requestID)
	h.startNextQueuedSessionMessage(rootID, key)
}

func (h *WSHandler) startNextQueuedSessionMessage(rootID, key string) {
	if h == nil || h.AppContext == nil || rootID == "" || key == "" {
		return
	}
	streamHub := h.AppContext.GetSessionStreamHub()
	item, queue, ok := streamHub.PopQueuedSessionMessage(key, "")
	if !ok {
		return
	}
	streamHub.BroadcastSessionQueueUpdated(rootID, key, queue)
	sessionType := session.TypeChat
	sessionName := ""
	shell := ""
	runtimeRootPath := ""
	uc := &usecase.Service{Registry: h.AppContext}
	if current, err := uc.GetSession(context.Background(), usecase.GetSessionInput{RootID: rootID, Key: key}); err == nil && current != nil {
		sessionType = current.Type
		sessionName = current.Name
		shell = current.Shell
		runtimeRootPath = sessionRuntimeRootPath(current)
	}
	go h.runSessionMessage(sessionMessageJob{
		RootID:          rootID,
		RuntimeRootPath: runtimeRootPath,
		Key:             key,
		SessionType:     sessionType,
		SessionName:     sessionName,
		Shell:           shell,
		User:            item.PendingUserMessage,
		RequestID:       item.ID,
		ClientCtx:       item.ClientCtx,
		Queued:          true,
	})
}

func sessionRuntimeRootPath(current *session.Session) string {
	if current == nil || current.RelatedWorktree == nil {
		return ""
	}
	if strings.TrimSpace(current.TaskID) == "" && strings.TrimSpace(current.Source) != "worktree" {
		return ""
	}
	return strings.TrimSpace(current.RelatedWorktree.Path)
}

func (h *WSHandler) handleSessionReady(clientID string, req WSRequest) {
	if h.AppContext == nil {
		return
	}
	rootID := getString(req.Payload, "root_id")
	key := getString(req.Payload, "session_key")
	eventCursor := getString(req.Payload, "event_cursor")
	if rootID == "" || key == "" {
		return
	}
	streamHub := h.AppContext.GetSessionStreamHub()
	streamHub.BindSessionClient(key, clientID)
	streamHub.ReplayPending(rootID, clientID, key, eventCursor)
}

func (h *WSHandler) sessionMessageContext() (context.Context, context.CancelFunc) {
	parentCtx := context.Background()
	if h != nil && h.AppContext != nil {
		if agentPool := h.AppContext.GetAgentPool(); agentPool != nil {
			parentCtx = agentPool.Context()
		}
	}
	return context.WithCancel(parentCtx)
}

func (h *WSHandler) handleSessionCancel(ctx context.Context, conn *websocket.Conn, clientID string, req WSRequest) {
	rootID := getString(req.Payload, "root_id")
	key := getString(req.Payload, "session_key")
	if rootID == "" || key == "" {
		h.sendWSError(conn, clientID, req.ID, "invalid_request", "root_id and session_key required")
		return
	}
	log.Printf("[ws] session.cancel root=%s session=%s request=%s", rootID, key, req.ID)

	streamHub := h.AppContext.GetSessionStreamHub()
	if queue, ok := streamHub.FreezeQueuedSessionMessages(key); ok {
		log.Printf("[ws] session.queue.freeze root=%s session=%s request=%s", rootID, key, req.ID)
		streamHub.BroadcastSessionQueueUpdated(rootID, key, queue)
	}

	uc := &usecase.Service{Registry: h.AppContext}
	if err := uc.CancelSessionTurn(ctx, usecase.CancelSessionTurnInput{
		RootID: rootID,
		Key:    key,
	}); err != nil {
		if queue, changed := streamHub.UnfreezeQueuedSessionMessages(key); changed {
			streamHub.BroadcastSessionQueueUpdated(rootID, key, queue)
		}
		log.Printf("[ws] session.cancel.error root=%s session=%s request=%s err=%v", rootID, key, req.ID, err)
		h.sendWSError(conn, clientID, req.ID, "session.cancel_failed", err.Error())
		return
	}
}

func (h *WSHandler) handleSessionQueueRemove(_ context.Context, conn *websocket.Conn, clientID string, req WSRequest) {
	rootID := getString(req.Payload, "root_id")
	key := getString(req.Payload, "session_key")
	queueID := strings.TrimSpace(getString(req.Payload, "queue_id"))
	if rootID == "" || key == "" || queueID == "" {
		h.sendWSError(conn, clientID, req.ID, "invalid_request", "root_id, session_key and queue_id required")
		return
	}
	streamHub := h.AppContext.GetSessionStreamHub()
	queue := streamHub.RemoveQueuedSessionMessage(key, queueID)
	streamHub.BroadcastSessionQueueUpdated(rootID, key, queue)
	if req.ID != "" {
		h.sendWSAccepted(conn, clientID, req.ID, rootID, key)
	}
}

func (h *WSHandler) handleSessionQueueUpdate(_ context.Context, conn *websocket.Conn, clientID string, req WSRequest) {
	rootID := getString(req.Payload, "root_id")
	key := getString(req.Payload, "session_key")
	queueID := strings.TrimSpace(getString(req.Payload, "queue_id"))
	content := getString(req.Payload, "content")
	if rootID == "" || key == "" || queueID == "" || strings.TrimSpace(content) == "" {
		h.sendWSError(conn, clientID, req.ID, "invalid_request", "root_id, session_key, queue_id and content required")
		return
	}
	streamHub := h.AppContext.GetSessionStreamHub()
	queue := streamHub.UpdateQueuedSessionMessage(key, queueID, content)
	streamHub.BroadcastSessionQueueUpdated(rootID, key, queue)
	if req.ID != "" {
		h.sendWSAccepted(conn, clientID, req.ID, rootID, key)
	}
}

func (h *WSHandler) handleSessionQueueSendNow(ctx context.Context, conn *websocket.Conn, clientID string, req WSRequest) {
	rootID := getString(req.Payload, "root_id")
	key := getString(req.Payload, "session_key")
	queueID := strings.TrimSpace(getString(req.Payload, "queue_id"))
	if rootID == "" || key == "" || queueID == "" {
		h.sendWSError(conn, clientID, req.ID, "invalid_request", "root_id, session_key and queue_id required")
		return
	}
	streamHub := h.AppContext.GetSessionStreamHub()
	streamHub.BindSessionClient(key, clientID)
	queue, ok := streamHub.PromoteQueuedSessionMessage(key, queueID)
	if !ok {
		h.sendWSError(conn, clientID, req.ID, "not_found", "queued message not found")
		return
	}
	streamHub.BroadcastSessionQueueUpdated(rootID, key, queue)
	if req.ID != "" {
		h.sendWSAccepted(conn, clientID, req.ID, rootID, key)
	}
	if !streamHub.IsSessionReplying(key) {
		h.startNextQueuedSessionMessage(rootID, key)
		return
	}
	uc := &usecase.Service{Registry: h.AppContext}
	if err := uc.CancelSessionTurn(ctx, usecase.CancelSessionTurnInput{RootID: rootID, Key: key}); err != nil {
		log.Printf("[ws] session.queue.send_now.cancel.error root=%s session=%s request=%s err=%v", rootID, key, req.ID, err)
	}
}

func (h *WSHandler) sendWSError(conn *websocket.Conn, clientID, id, code, message string) {
	resp := WSResponse{
		ID:   id,
		Type: "session.error",
		Error: &WSResponseError{
			Code:    code,
			Message: message,
		},
		Payload: map[string]any{},
	}
	_ = h.writeWSJSON(clientID, conn, resp)
}

func (h *WSHandler) sendE2EEError(conn *websocket.Conn, id, code string) {
	resp := WSResponse{
		ID:   id,
		Type: "e2ee.error",
		Payload: map[string]any{
			"code": code,
		},
	}
	_ = h.writeWSJSON("", conn, resp)
}

func (h *WSHandler) sendWSAccepted(conn *websocket.Conn, clientID, requestID, rootID, sessionKey string) {
	h.sendWSAcceptedAt(conn, clientID, requestID, rootID, sessionKey, time.Time{})
}

func (h *WSHandler) sendWSAcceptedAt(conn *websocket.Conn, clientID, requestID, rootID, sessionKey string, timestamp time.Time) {
	payload := map[string]any{
		"request_id":  requestID,
		"root_id":     rootID,
		"session_key": sessionKey,
	}
	if !timestamp.IsZero() {
		payload["timestamp"] = timestamp.UTC()
	}
	resp := WSResponse{
		ID:      requestID,
		Type:    "session.accepted",
		Payload: payload,
	}
	_ = h.writeWSJSON(clientID, conn, resp)
}

func (h *WSHandler) reserveClientRequest(requestID string) (time.Time, bool) {
	requestID = strings.TrimSpace(requestID)
	now := time.Now().UTC()
	if requestID == "" {
		return now, true
	}
	h.requestMu.Lock()
	defer h.requestMu.Unlock()
	if h.requests == nil {
		h.requests = make(map[string]time.Time)
	}
	cutoff := time.Now().Add(-24 * time.Hour)
	for id, seenAt := range h.requests {
		if seenAt.Before(cutoff) {
			delete(h.requests, id)
		}
	}
	if seenAt, exists := h.requests[requestID]; exists {
		return seenAt, false
	}
	h.requests[requestID] = now
	return now, true
}

func (h *WSHandler) writeWSJSON(clientID string, conn *websocket.Conn, resp WSResponse) error {
	if h.AppContext != nil {
		return h.AppContext.GetSessionStreamHub().WriteJSON(clientID, conn, resp)
	}
	return conn.WriteJSON(resp)
}

func updateToEvent(update agenttypes.Event) *StreamEvent {
	switch update.Type {
	case agenttypes.EventTypeMessageChunk:
		if chunk, ok := update.Data.(agenttypes.MessageChunk); ok {
			return &StreamEvent{Type: "message_chunk", Data: chunk}
		}
	case agenttypes.EventTypeThoughtChunk:
		if chunk, ok := update.Data.(agenttypes.ThoughtChunk); ok {
			return &StreamEvent{Type: "thought_chunk", Data: chunk}
		}
	case agenttypes.EventTypeToolCall:
		if tc, ok := update.Data.(agenttypes.ToolCall); ok {
			return &StreamEvent{Type: "tool_call", Data: tc}
		}
	case agenttypes.EventTypeToolUpdate:
		if tu, ok := update.Data.(agenttypes.ToolCall); ok {
			return &StreamEvent{Type: "tool_call_update", Data: tu}
		}
	case agenttypes.EventTypeTodoUpdate:
		if todo, ok := update.Data.(agenttypes.TodoUpdate); ok {
			return &StreamEvent{Type: "todo_update", Data: todo}
		}
	case agenttypes.EventTypePlanUpdate:
		if plan, ok := update.Data.(agenttypes.PlanUpdate); ok {
			return &StreamEvent{Type: "plan_update", Data: plan}
		}
	case agenttypes.EventTypeCompact:
		if compact, ok := update.Data.(agenttypes.CompactNotice); ok {
			return &StreamEvent{Type: "compact_notice", Data: compact}
		}
	case agenttypes.EventTypeLogin:
		if login, ok := update.Data.(agenttypes.LoginNotice); ok {
			return &StreamEvent{Type: "login_notice", Data: login}
		}
	case agenttypes.EventTypeMessageDone:
		if done, ok := update.Data.(agenttypes.MessageDone); ok {
			return &StreamEvent{Type: "message_done", Data: done}
		}
		return &StreamEvent{Type: "message_done", Data: agenttypes.MessageDone{}}
	case agenttypes.EventTypeRecovery:
		if recovery, ok := update.Data.(agenttypes.RecoveryStatus); ok {
			return &StreamEvent{Type: "recovery", Data: recovery}
		}
		return &StreamEvent{Type: "recovery", Data: agenttypes.RecoveryStatus{}}
	}
	return nil
}

func normalizeAgentErrorMessage(err error) string {
	if err == nil {
		return "Unknown error"
	}
	raw := strings.TrimSpace(err.Error())
	if raw == "" {
		return "Unknown error"
	}
	var payload struct {
		Message string `json:"message"`
	}
	if strings.HasPrefix(raw, "{") && json.Unmarshal([]byte(raw), &payload) == nil && strings.TrimSpace(payload.Message) != "" {
		return strings.TrimSpace(payload.Message)
	}
	return raw
}

func parsePlanMessage(content string) (bool, string) {
	trimmed := strings.TrimSpace(content)
	lower := strings.ToLower(trimmed)
	if lower == "/plan" {
		return true, ""
	}
	if strings.HasPrefix(lower, "/plan ") {
		return true, strings.TrimSpace(trimmed[len("/plan"):])
	}
	return false, content
}

func getString(payload map[string]any, key string) string {
	if payload == nil {
		return ""
	}
	if value, ok := payload[key]; ok {
		if s, ok := value.(string); ok {
			return s
		}
	}
	return ""
}

func getInt(payload map[string]any, key string) int {
	if payload == nil {
		return 0
	}
	value, ok := payload[key]
	if !ok {
		return 0
	}
	switch typed := value.(type) {
	case int:
		return typed
	case float64:
		return int(typed)
	case string:
		parsed := 0
		for _, ch := range strings.TrimSpace(typed) {
			if ch < '0' || ch > '9' {
				return 0
			}
			parsed = parsed*10 + int(ch-'0')
		}
		return parsed
	default:
		return 0
	}
}

func normalizeFastServiceValue(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "on":
		return "on"
	case "off":
		return "off"
	default:
		return ""
	}
}

func getBool(payload map[string]any, key string) bool {
	if payload == nil {
		return false
	}
	value, ok := payload[key]
	if !ok {
		return false
	}
	switch typed := value.(type) {
	case bool:
		return typed
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "1", "true", "yes", "on", "fast":
			return true
		default:
			return false
		}
	default:
		return false
	}
}

func parseStringMap(raw any) map[string]string {
	items, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	out := make(map[string]string, len(items))
	for key, value := range items {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		switch v := value.(type) {
		case string:
			if trimmed := strings.TrimSpace(v); trimmed != "" {
				out[key] = trimmed
			}
		case []any:
			parts := make([]string, 0, len(v))
			for _, item := range v {
				if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
					parts = append(parts, strings.TrimSpace(text))
				}
			}
			if len(parts) > 0 {
				out[key] = strings.Join(parts, ", ")
			}
		}
	}
	return out
}

func parseClientContext(payload map[string]any, rootID string) usecase.ClientContext {
	ctx := usecase.ClientContext{CurrentRoot: rootID}
	if payload == nil {
		return ctx
	}
	raw, ok := payload["context"]
	if !ok || raw == nil {
		return ctx
	}
	body, err := json.Marshal(raw)
	if err != nil {
		return ctx
	}
	if err := json.Unmarshal(body, &ctx); err != nil {
		return ctx
	}
	if ctx.CurrentRoot == "" {
		ctx.CurrentRoot = rootID
	}
	return ctx
}
