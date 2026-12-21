import type { Session } from "./session";
import type { TaskDetail } from "./tasks";

export function normalizePathForRoot(value: string, rootPath?: string): string {
  const path = String(value || "").replace(/\\/g, "/").replace(/\/+$/g, "");
  const root = String(rootPath || "").replace(/\\/g, "/").replace(/\/+$/g, "");
  if (root && path === root) return "";
  if (root && path.startsWith(`${root}/`)) return path.slice(root.length + 1);
  return path;
}

export function sessionWorktreePath(
  session: Pick<Session, "source" | "task_id" | "related_worktree"> | null,
  taskDetailsById: Record<string, TaskDetail>,
): string | undefined {
  // Match sessionRuntimeRootPath on the server. A file watcher can also record
  // an incidental worktree for a session that still runs in the project root.
  if (session?.task_id) {
    return taskDetailsById[session.task_id]?.task.worktree_path || session.related_worktree?.path;
  }
  if (session?.source === "worktree") return session.related_worktree?.path;
}

export function resolveSessionMarkdownPath(
  path: string,
  rootPath?: string | null,
  worktreePath?: string,
): string {
  if (!path || !worktreePath) return path;
  const worktree = normalizePathForRoot(worktreePath);
  const relative = normalizePathForRoot(path, rootPath ?? undefined);
  // Keep explicit external paths and links already targeting a MindFS worktree.
  if (/^(?:\/|[a-z]:\/)/i.test(relative) || relative.startsWith(".worktree/")) {
    return path;
  }
  const prefix = normalizePathForRoot(worktree, rootPath ?? undefined);
  if (!prefix || relative.startsWith(`${prefix}/`)) return path;
  return `${worktree}/${relative}`;
}

export async function shouldRedirectToRelayNodes(
  status: number,
  errorCode: string,
  probeNodeStatus: () => Promise<number>,
): Promise<boolean> {
  // Connector outages are recoverable. Keep the page and its reconnect loop.
  if (["node_offline", "connector_unavailable"].includes(errorCode)) return false;
  if (["forbidden", "node_not_found"].includes(errorCode)) {
    return true;
  }
  if (![403, 404].includes(status)) return false;
  // A file or directory error does not establish that the node is unavailable.
  try {
    return [403, 404].includes(await probeNodeStatus());
  } catch {
    return false;
  }
}
