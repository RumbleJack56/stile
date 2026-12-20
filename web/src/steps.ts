import { useNavigate, useRouter } from "@tanstack/react-router";
import { useEffect, useMemo, useRef, useState } from "react";
import { DiffLine, Hunk } from "./api";
import { announce } from "./Announcer";
import { currentIndex } from "./reading";
import { flashArrival, moveTo } from "./reviewMoves";

const mergeWithinContextLines = 2;

export type StepSearch = { hunk?: number; step?: number };

function positiveInteger(value: unknown): number | undefined {
  const number = typeof value === "string" && /^\d+$/.test(value) ? Number(value) : value;
  return typeof number === "number" && Number.isInteger(number) && number > 0 ? number : undefined;
}

export function parseStepSearch(search: Record<string, unknown>): StepSearch {
  const hunk = positiveInteger(search.hunk);
  return hunk === undefined ? {} : { hunk, step: positiveInteger(search.step) ?? 1 };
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

export function clampWalk(walk: Walk | null, counts: number[]): Walk | null {
  if (!walk || walk.hunk >= counts.length) return null;
  return { hunk: walk.hunk, step: Math.min(walk.step, counts[walk.hunk]) };
}

export function restoreWalk(search: StepSearch, counts: number[]): Walk | null {
  return clampWalk(search.hunk === undefined ? null : { hunk: search.hunk - 1, step: search.step ?? 1 }, counts);
}

export function useStepWalk(projectId: string, sessionId: string, hunks: Hunk[], selected: string) {
  const router = useRouter();
  const navigate = useNavigate();
  const counts = useMemo(() => hunks.map((hunk) => deriveSteps(hunk.lines).count), [hunks]);
  const [walk, setWalk] = useState<Walk | null>(() => restoreWalk(router.state.location.search as StepSearch, counts));
  const walkRef = useRef(walk);
  const active = clampWalk(walk, counts);

  useEffect(() => {
    const restored = restoreWalk(router.state.location.search as StepSearch, counts);
    walkRef.current = restored;
    setWalk(restored);
  }, [selected]);

  function goTo(next: Walk | null) {
    walkRef.current = next;
    setWalk(next);
    navigate({
      to: "/p/$projectId/s/$sessionId",
      params: { projectId, sessionId },
      search: (previous) => ({ ...previous, hunk: next ? next.hunk + 1 : undefined, step: next?.step }),
      replace: true,
      resetScroll: false,
      viewTransition: false,
    });
    if (next) announce(`Step ${next.step} of ${counts[next.hunk]}, hunk ${next.hunk + 1} of ${hunks.length}`);
  }

  function stepBy(direction: 1 | -1) {
    if (hunks.length === 0) {
      announce("No hunks to step through");
      return;
    }
    const current = clampWalk(walkRef.current, counts);
    if (!current) {
      if (direction > 0) goTo({ hunk: Math.max(0, currentIndex([...document.querySelectorAll(".hunk")])), step: 1 });
      else announce("Not stepping. Press s to step through the changes.");
    } else if (direction > 0) {
      if (current.step < counts[current.hunk]) goTo({ hunk: current.hunk, step: current.step + 1 });
      else if (current.hunk + 1 < hunks.length) goTo({ hunk: current.hunk + 1, step: 1 });
      else announce("Last step");
    } else if (current.step > 1) {
      goTo({ hunk: current.hunk, step: current.step - 1 });
    } else if (current.hunk > 0) {
      goTo({ hunk: current.hunk - 1, step: counts[current.hunk - 1] });
    } else {
      announce("First step");
    }
  }

  function moveHunk(direction: 1 | -1) {
    const current = clampWalk(walkRef.current, counts);
    if (current) goTo({ hunk: Math.min(hunks.length - 1, Math.max(0, current.hunk + direction)), step: 1 });
    else moveTo(".hunk", direction, "Hunk", ".diff-scroll");
  }

  function jumpToHunk(index: number) {
    if (clampWalk(walkRef.current, counts)) {
      goTo({ hunk: index, step: 1 });
      return;
    }
    const element = document.querySelectorAll<HTMLElement>(".hunk")[index];
    if (!element) return;
    element.querySelector<HTMLElement>(".diff-scroll")?.focus({ preventScroll: true });
    element.scrollIntoView({ block: "start" });
    flashArrival(element);
    announce(`Hunk ${index + 1} of ${hunks.length}`);
  }

  function leave() {
    const current = clampWalk(walkRef.current, counts);
    goTo(null);
    announce("Left step mode");
    requestAnimationFrame(() => document.querySelectorAll<HTMLElement>(".hunk")[current?.hunk ?? 0]?.querySelector<HTMLElement>(".diff-scroll")?.focus({ preventScroll: true }));
  }

  function start() {
    stepBy(1);
    requestAnimationFrame(() => document.querySelector<HTMLElement>(".stepbar .next")?.focus());
  }

  return { walkRef, counts, active, goTo, stepBy, moveHunk, jumpToHunk, leave, start };
}
