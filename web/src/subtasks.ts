import { CommitSummary, SessionDetail } from "./api";

export function subtaskNumber(commits: Pick<CommitSummary, "id">[], id: string): { number: number; total: number } | null {
  const index = commits.findIndex((commit) => commit.id === id);
  return index === -1 ? null : { number: commits.length - index, total: commits.length };
}

export function replacementFor(gone: string, before: CommitSummary[], after: CommitSummary[]): CommitSummary | undefined {
  const position = before.length - before.findIndex((commit) => commit.id === gone);
  const { subject } = before.at(-position)!;
  const samePlace = after.at(-position);
  const sameSubject = after.filter((commit) => commit.subject === subject && !before.some(({ id }) => id === commit.id));
  return sameSubject.find((commit) => commit === samePlace) ?? sameSubject[0] ?? samePlace ?? after[0];
}

export function firstSubtask(session: Pick<SessionDetail, "commits" | "uncommitted">): string | null {
  if (session.commits.length > 0) return session.commits[session.commits.length - 1].id;
  return session.uncommitted.files > 0 ? "uncommitted" : null;
}
