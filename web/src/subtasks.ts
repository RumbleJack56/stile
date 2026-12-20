import { CommitSummary, SessionDetail } from "./api";

// Subtasks are the session's commits, numbered oldest first: the order the agent did them in.
export function subtaskNumber(commits: Pick<CommitSummary, "id">[], id: string): { number: number; total: number } | null {
  const index = commits.findIndex((commit) => commit.id === id);
  return index === -1 ? null : { number: commits.length - index, total: commits.length };
}

export function firstSubtask(session: Pick<SessionDetail, "commits" | "uncommitted">): string | null {
  if (session.commits.length > 0) return session.commits[session.commits.length - 1].id;
  return session.uncommitted.files > 0 ? "uncommitted" : null;
}
