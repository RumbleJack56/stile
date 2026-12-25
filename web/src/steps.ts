import { useNavigate, useRouter } from "@tanstack/react-router";
import { useEffect, useMemo, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { DiffLine, Hunk } from "./api";
import { announce } from "./Announcer";
import { usePref, reviewModeKey } from "./prefs";
import { hunkElement } from "./reading";

const mergeWithinContextLines = 2;
const scrollEdgePx = 48;
const topbarClearancePx = 64;
const scrollStepOfWindow = 0.8;
const hunkTopMaxOfWindow = 0.4;

export type StepSearch = { hunk?: number; step?: number };

function positiveInteger(value: unknown): number | undefined {
  const number = typeof value === "string" && /^\d+$/.test(value) ? Number(value) : value;
  return typeof number === "number" && Number.isInteger(number) && number > 0 ? number : undefined;
}

export function parseStepSearch(search: Record<string, unknown>): StepSearch {
  const hunk = positiveInteger(search.hunk);
  return hunk === undefined ? {} : { hunk, step: positiveInteger(search.step) };
}

export function commitIn(location?: { search: unknown }): string | undefined {
  return (location?.search as { commit?: string } | undefined)?.commit;
}

export function deriveSteps(lines: DiffLine[]): { stepOf: number[]; count: number } {
  const stepOf = new Array<number>(lines.length).fill(0);
  let count = 0;
  let contextSinceChange = Infinity;
  lines.forEach((line, index) => {
    if (line.kind === "context") {
      contextSinceChange += 1;
      return;
    }
    if (contextSinceChange > mergeWithinContextLines) count += 1;
    stepOf[index] = count;
    contextSinceChange = 0;
  });
  return { stepOf, count };
}

export function rowInStep(line: DiffLine, step: number, stepping: number | undefined): { kind: DiffLine["kind"]; current: boolean } | null {
  if (stepping === undefined || step === 0) return { kind: line.kind, current: false };
  if (step === stepping) return { kind: line.kind, current: true };
  const applied = step < stepping;
  if (line.kind === "add" ? !applied : applied) return null;
  return { kind: "context", current: false };
}

export type Walk = { hunk: number; step: number };

export type ReviewMode = "hunks" | "steps";

export function clampWalk(walk: Walk | null, counts: number[]): Walk | null {
  if (!walk || counts.length === 0) return null;
  const hunk = Math.min(Math.max(0, walk.hunk), counts.length - 1);
  return { hunk, step: Math.min(Math.max(1, walk.step), Math.max(1, counts[hunk])) };
}

export function restoreWalk(search: StepSearch, counts: number[]): Walk | null {
  return clampWalk(search.hunk === undefined ? { hunk: 0, step: 1 } : { hunk: search.hunk - 1, step: search.step ?? 1 }, counts);
}

function bringIntoView({ hunk, step }: Walk) {
  const element = hunkElement(hunk);
  if (!element) return;
  element.querySelector<HTMLElement>(".diff-scroll")?.focus({ preventScroll: true });
  const { top } = element.getBoundingClientRect();
  if (step === 1 && (top < topbarClearancePx || top > window.innerHeight * hunkTopMaxOfWindow)) element.scrollIntoView({ block: "start" });
}

export function useWalk(projectId: string, sessionId: string, hunks: Hunk[], selected: string, replaced?: string) {
  const router = useRouter();
  const navigate = useNavigate();
  const counts = useMemo(() => hunks.map((hunk) => deriveSteps(hunk.lines).count), [hunks]);
  const [mode, setMode] = usePref<ReviewMode>(reviewModeKey, "hunks");
  const [walk, setWalk] = useState<Walk | null>(() => restoreWalk(router.state.location.search as StepSearch, counts));
  const walkRef = useRef(walk);
  const unseen = useRef<string | undefined>(undefined);
  const current = clampWalk(walk, counts);

  useEffect(() => {
    if (replaced) return;
    const restored = restoreWalk(router.state.location.search as StepSearch, counts);
    walkRef.current = restored;
    setWalk(restored);
  }, [selected]);

  function place(next: Walk, inMode: ReviewMode = mode) {
    walkRef.current = next;
    setWalk(next);
    navigate({
      to: "/p/$projectId/s/$sessionId",
      params: { projectId, sessionId },
      search: (previous) => ({ ...previous, ...(replaced && { commit: selected }), hunk: next.hunk + 1, step: inMode === "steps" ? next.step : undefined }),
      replace: true,
      resetScroll: false,
      viewTransition: false,
    });
  }

  function follow(before: Hunk[], commented?: string) {
    const read = before[walkRef.current?.hunk ?? 0];
    const same = hunks.findIndex((hunk) => hunk.id === read?.id);
    const box = hunks.findIndex((hunk) => hunk.id === commented);
    const hunk = [same, box, hunks.findIndex(({ file }) => file === read?.file), 0].find((index) => index !== -1)!;
    unseen.current = same === -1 || (commented && box === -1) ? hunks[hunk]?.id : undefined;
    place({ hunk, step: same === -1 ? 1 : (walkRef.current?.step ?? 1) });
  }

  function subtaskIsLoading(): boolean {
    return commitIn(router.state.location) !== commitIn(router.state.resolvedLocation);
  }

  function goTo(next: Walk, inMode: ReviewMode = mode, lead = "") {
    if (subtaskIsLoading()) return;
    flushSync(() => place(next, inMode));
    bringIntoView(next);
    announce(lead + (inMode === "steps" ? `Step ${next.step} of ${counts[next.hunk]}, hunk ${next.hunk + 1} of ${hunks.length}` : `Hunk ${next.hunk + 1} of ${hunks.length}`));
  }

  function now(): Walk | null {
    const found = clampWalk(walkRef.current, counts);
    if (!found) announce("No hunks here");
    return found;
  }

  function moveHunk(direction: 1 | -1) {
    const at = now();
    if (!at) return;
    const hunk = at.hunk + direction;
    if (hunk < 0) announce("First hunk of this subtask");
    else if (hunk >= hunks.length) announce("Last hunk of this subtask. Press l for the next one.");
    else goTo({ hunk, step: direction > 0 ? 1 : mode === "steps" ? counts[hunk] : 1 });
  }

  function stepBy(direction: 1 | -1) {
    const at = now();
    if (!at) return;
    if (direction > 0 && at.step < counts[at.hunk]) goTo({ hunk: at.hunk, step: at.step + 1 });
    else if (direction < 0 && at.step > 1) goTo({ hunk: at.hunk, step: at.step - 1 });
    else moveHunk(direction);
  }

  function scrollIfUnread(direction: 1 | -1): boolean {
    const rows = document.querySelectorAll<HTMLElement>("tr.current");
    if (rows.length === 0) return false;
    const first = rows[0];
    const last = rows[rows.length - 1];
    const distance = Math.round(window.innerHeight * scrollStepOfWindow);
    if (direction > 0 && last.getBoundingClientRect().bottom > window.innerHeight - scrollEdgePx) {
      window.scrollBy(0, distance);
      return true;
    }
    if (direction < 0 && first.getBoundingClientRect().top < topbarClearancePx - scrollEdgePx) {
      window.scrollBy(0, -distance);
      return true;
    }
    return false;
  }

  function move(direction: 1 | -1) {
    if (mode === "hunks") moveHunk(direction);
    else if (!scrollIfUnread(direction)) stepBy(direction);
  }

  function moveFile(direction: 1 | -1) {
    const at = now();
    if (!at) return;
    const file = hunks[at.hunk].file;
    let index = at.hunk;
    if (direction > 0) {
      while (index < hunks.length && hunks[index].file === file) index += 1;
      if (index >= hunks.length) {
        announce("Last file of this subtask");
        return;
      }
    } else {
      while (index >= 0 && hunks[index].file === file) index -= 1;
      if (index < 0) {
        announce("First file of this subtask");
        return;
      }
      while (index > 0 && hunks[index - 1].file === hunks[index].file) index -= 1;
    }
    goTo({ hunk: index, step: 1 });
  }

  function jumpToHunk(index: number, lead?: string) {
    goTo({ hunk: index, step: 1 }, mode, lead);
  }

  function switchMode(next: ReviewMode) {
    if (next === mode) return;
    setMode(next);
    const at = clampWalk(walkRef.current, counts);
    const fromSwitch = document.activeElement?.closest(".mode-switch");
    if (at && fromSwitch) place({ hunk: at.hunk, step: 1 }, next);
    else if (at) goTo({ hunk: at.hunk, step: 1 }, next);
    announce(next === "steps" ? "Step mode: j and k walk each change inside a hunk" : "Hunk mode: j and k move a hunk at a time");
  }

  return { walkRef, unseen, follow, counts, current, mode, stepping: mode === "steps", move, moveFile, jumpToHunk, switchMode, subtaskIsLoading };
}
