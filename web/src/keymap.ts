import { useMemo } from "react";
import { clearPref, keysKey, readPref, usePref, writePref } from "./prefs";

export const groups = ["Go to", "Commits", "Files", "Hunks", "Steps", "Comments", "Session", "Layout", "Search", "Help"] as const;

type Group = (typeof groups)[number];

type Action = { group: Group; label: string; keys: string; fixed?: boolean };

export const actions = {
  "go-projects": { group: "Go to", label: "Home", keys: "g p" },
  "go-new": { group: "Go to", label: "New session", keys: "g n" },
  "go-sessions": { group: "Go to", label: "All sessions", keys: "g s" },
  "go-settings": { group: "Go to", label: "Settings", keys: "Mod+.", fixed: true },
  "go-uncommitted": { group: "Go to", label: "Uncommitted changes", keys: "g u" },
  "go-overview": { group: "Go to", label: "Session overview", keys: "g o" },
  "commit-previous": { group: "Commits", label: "Previous subtask (older commit)", keys: "h" },
  "commit-next": { group: "Commits", label: "Next subtask (newer commit, then the uncommitted changes)", keys: "l" },
  "commit-first": { group: "Commits", label: "First subtask", keys: "H" },
  "commit-last": { group: "Commits", label: "Latest changes", keys: "L" },
  "file-previous": { group: "Files", label: "Previous file", keys: "K" },
  "file-next": { group: "Files", label: "Next file", keys: "J" },
  "hunk-previous": { group: "Hunks", label: "Previous hunk (previous change in step mode)", keys: "k" },
  "hunk-next": { group: "Hunks", label: "Next hunk (next change in step mode)", keys: "j" },
  "show-all": { group: "Hunks", label: "Show every hunk, or focus on the current one", keys: "a" },
  "undecided-next": { group: "Hunks", label: "Next change not accepted yet, across subtasks", keys: "n" },
  "undecided-previous": { group: "Hunks", label: "Previous change not accepted yet, across subtasks", keys: "N" },
  accept: { group: "Hunks", label: "Accept the current change and go to the next one not accepted", keys: "v" },
  "accept-undo": { group: "Hunks", label: "Take back the last acceptance", keys: "u" },
  step: { group: "Steps", label: "Switch between hunk mode and step mode", keys: "s" },
  "step-leave": { group: "Steps", label: "Back to hunk mode", keys: "Escape", fixed: true },
  comment: { group: "Comments", label: "Comment on the current step, or on the current hunk", keys: "c" },
  "submit-review": { group: "Comments", label: "Submit your comments for revision", keys: "S" },
  "next-step": { group: "Session", label: "Take the next step, or continue the latest session on the home page", keys: "Enter", fixed: true },
  refresh: { group: "Session", label: "Refresh the changes", keys: "r" },
  "copy-start": { group: "Session", label: "Copy the get-started command", keys: "y" },
  "toggle-rail": { group: "Layout", label: "Show or hide the sidebar", keys: "b" },
  "toggle-panel": { group: "Layout", label: "Show or hide the review panel", keys: "B" },
  theme: { group: "Layout", label: "Switch theme (system, light, dark)", keys: "t" },
  search: { group: "Search", label: "Search sessions, commits, files and actions", keys: "Mod+k", fixed: true },
  shortcuts: { group: "Help", label: "Show the keyboard shortcuts", keys: "Mod+/", fixed: true },
} as const satisfies Record<string, Action>;

export type ActionId = keyof typeof actions;

export function modifierName(): string {
  return /Mac|iPhone|iPad/.test(navigator.userAgent) ? "⌘" : "Ctrl";
}

export function keyCaps(binding: string): string[][] {
  return binding.split(" ").map((key) => {
    if (key.startsWith("Mod+")) return [modifierName(), key.slice(4).toUpperCase()];
    return [key === "Escape" ? "Esc" : key];
  });
}

export const actionIds = Object.keys(actions) as ActionId[];

const maxKeysInBinding = 2;

type Overrides = Partial<Record<ActionId, string>>;

function isKey(key: string): boolean {
  return [...key].length === 1 && key !== " ";
}

export function isValidBinding(binding: string): boolean {
  const keys = binding.split(" ");
  return keys.length >= 1 && keys.length <= maxKeysInBinding && keys.every(isKey);
}

function parseOverrides(raw: string): Overrides {
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return {};
  }
  if (typeof parsed !== "object" || parsed === null) return {};
  const overrides: Overrides = {};
  for (const id of actionIds) {
    const value = (parsed as Record<string, unknown>)[id];
    if (!("fixed" in actions[id]) && typeof value === "string" && isValidBinding(value)) overrides[id] = value;
  }
  return overrides;
}

function bindingIn(overrides: Overrides, id: ActionId): string {
  return overrides[id] ?? actions[id].keys;
}

export function bindingFor(id: ActionId): string {
  return bindingIn(parseOverrides(readPref(keysKey, "{}")), id);
}

export function useBindings(): (id: ActionId) => string {
  const [raw] = usePref<string>(keysKey, "{}");
  const overrides = useMemo(() => parseOverrides(raw), [raw]);
  return useMemo(() => (id: ActionId) => bindingIn(overrides, id), [overrides]);
}

export function useOverriddenActions(): Set<ActionId> {
  const [raw] = usePref<string>(keysKey, "{}");
  return useMemo(() => new Set(Object.keys(parseOverrides(raw)) as ActionId[]), [raw]);
}

function overlaps(first: string, second: string): boolean {
  return first === second || first.startsWith(`${second} `) || second.startsWith(`${first} `);
}

export function bindingProblem(id: ActionId, binding: string): string {
  if (!isValidBinding(binding)) return "Use one or two single characters, like j or g p.";
  const overrides = parseOverrides(readPref(keysKey, "{}"));
  for (const other of actionIds) {
    if (other === id) continue;
    const taken = bindingIn(overrides, other);
    if (overlaps(taken, binding)) return `${binding} is already ${actions[other].label.replace(/ \(.*\)$/, "").toLowerCase()}. Change that one first.`;
  }
  return "";
}

export function rebind(id: ActionId, binding: string) {
  const overrides = parseOverrides(readPref(keysKey, "{}"));
  if (binding === actions[id].keys) delete overrides[id];
  else overrides[id] = binding;
  if (Object.keys(overrides).length === 0) clearPref(keysKey);
  else writePref(keysKey, JSON.stringify(overrides));
}

export function resetBinding(id: ActionId) {
  rebind(id, actions[id].keys);
}

export function resetAllBindings() {
  clearPref(keysKey);
}
