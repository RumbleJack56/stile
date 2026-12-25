import { useRouter } from "@tanstack/react-router";
import { OverviewCommit, Reviewable, SessionDetail, setAccepted } from "./api";
import { toast } from "./Announcer";
import { failureText, isOpen, placeComments } from "./Comments";
import { plural } from "./diffLines";

export function changesOf(commit: OverviewCommit): Reviewable[] {
  return [...commit.hunks, ...commit.file_changes];
}

export function toAccept(commit: OverviewCommit, session: SessionDetail): { free: string[]; held: number } {
  const placed = placeComments(session, commit.id);
  const unaccepted = changesOf(commit).filter((change) => !change.accepted);
  const free = unaccepted.filter((change) => !placed.get(change.id)?.some(isOpen)).map((change) => change.id);
  return { free, held: unaccepted.length - free.length };
}

export function heldNote(held: number): string {
  return held > 0 ? `; ${plural(held, "hunk")} with open comments left as they were` : "";
}

export function useAcceptChanges(projectId: string, sessionId: string) {
  const router = useRouter();
  return async (changes: Record<string, string[]>, done: string, focusAfter: () => HTMLElement | null) => {
    try {
      await setAccepted(projectId, sessionId, changes, true);
      await router.invalidate();
      toast(done);
      requestAnimationFrame(() => focusAfter()?.focus());
    } catch (failure) {
      toast(failureText(failure));
    }
  };
}
