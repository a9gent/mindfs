package usecase

import (
	"strings"
	"testing"

	agenttypes "mindfs/server/internal/agent/types"
)

func TestAsyncAskUserAnswerMessageUsesQuestionTitlesAndAnswers(t *testing.T) {
	toolCall := agenttypes.ToolCall{
		RawType: "request_user_input_async",
		Meta: map[string]any{
			"questions": []agenttypes.AskUserQuestionItem{
				{Question: "Where would you go?"},
				{Question: "Which activity?"},
			},
		},
	}

	message, err := asyncAskUserAnswerMessage(toolCall, map[string]string{
		"q_0": "The coast",
		"q_1": "Swimming",
	})
	if err != nil {
		t.Fatalf("asyncAskUserAnswerMessage returned error: %v", err)
	}
	for _, expected := range []string{"Where would you go?: The coast", "Which activity?: Swimming"} {
		if !strings.Contains(message, expected) {
			t.Fatalf("message %q does not contain %q", message, expected)
		}
	}
}

func TestAsyncAskUserAnswerMessageAcceptsPersistedQuestionMetadata(t *testing.T) {
	toolCall := agenttypes.ToolCall{
		RawType: "request_user_input_async",
		Meta: map[string]any{
			"questions": []any{
				map[string]any{
					"question": "Choose a destination?",
					"options":  []any{map[string]any{"label": "Coast"}},
				},
			},
		},
	}

	message, err := asyncAskUserAnswerMessage(toolCall, map[string]string{"q_0": "Coast"})
	if err != nil {
		t.Fatalf("asyncAskUserAnswerMessage returned error: %v", err)
	}
	if !strings.Contains(message, "Choose a destination?: Coast") {
		t.Fatalf("message = %q", message)
	}
}

func TestAsyncAskUserAnswerMessageRequiresEveryAnswer(t *testing.T) {
	toolCall := agenttypes.ToolCall{
		RawType: "request_user_input_async",
		Meta: map[string]any{
			"questions": []agenttypes.AskUserQuestionItem{
				{Question: "Question one?"},
				{Question: "Question two?"},
			},
		},
	}

	if _, err := asyncAskUserAnswerMessage(toolCall, map[string]string{"q_0": "Answer one"}); err == nil {
		t.Fatal("expected missing answer error")
	}
}
