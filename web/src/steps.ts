import { DiffLine } from "./api";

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
