import { CommitSummary, OverviewCommit } from "./api";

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

export function nextUnaccepted(oldestFirst: OverviewCommit[]): { commit: string; hunk?: number } | undefined {
  for (const { id, hunks } of oldestFirst) {
    const index = hunks.findIndex((hunk) => !hunk.accepted);
    if (index !== -1) return { commit: id, hunk: index + 1 };
  }
  const commit = oldestFirst.find(({ file_changes }) => file_changes.some((change) => !change.accepted));
  return commit && { commit: commit.id };
}

export function commitsSince<T extends Pick<CommitSummary, "id">>(oldestFirst: T[], tip: string, base: string): T[] {
  const index = oldestFirst.findIndex(({ id }) => id === tip);
  return index === -1 && tip !== base ? [] : oldestFirst.slice(index + 1);
}
