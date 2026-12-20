import { useEffect, useState, useSyncExternalStore } from "react";

export const groups = ["Go to", "Commits", "Files", "Hunks", "Steps", "Comments", "Session", "Layout", "Search", "Help"] as const;

type Shortcut = {
  id: string;
  group: (typeof groups)[number];
  label: string;
  keys: string[];
  run: () => void;
};

type Registration = { shortcuts: Shortcut[] };

const sequenceTimeoutMs = 1200;
const modifierKeys = new Set(["Shift", "Control", "Alt", "AltGraph", "Meta", "CapsLock"]);
const registrations = new Set<Registration>();
const listeners = new Set<() => void>();
let snapshot: Shortcut[] = [];
let pendingKeys = "";
let pendingTimer = 0;

function collect(): Shortcut[] {
  return [...registrations]
    .flatMap((registration) => registration.shortcuts)
    .sort((first, second) => groups.indexOf(first.group) - groups.indexOf(second.group));
}

function publish() {
  snapshot = collect();
  listeners.forEach((listener) => listener());
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function useRegisteredShortcuts(): Shortcut[] {
  return useSyncExternalStore(subscribe, () => snapshot);
}

export function useShortcuts(shortcuts: Shortcut[]) {
  const [registration] = useState<Registration>({ shortcuts });
  registration.shortcuts = shortcuts;
  const signature = shortcuts.map((shortcut) => [shortcut.id, shortcut.group, shortcut.label, ...shortcut.keys].join("|")).join(";");

  useEffect(() => {
    registrations.add(registration);
    publish();
    return () => {
      registrations.delete(registration);
      publish();
    };
  }, [registration, signature]);
}

function clearPending() {
  clearTimeout(pendingTimer);
  pendingKeys = "";
}

function isTyping(target: EventTarget | null): boolean {
  return (
    target instanceof HTMLElement &&
    (target.isContentEditable || target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement || target instanceof HTMLSelectElement)
  );
}

function handleKeyDown(event: KeyboardEvent) {
  if (event.defaultPrevented || event.isComposing || event.ctrlKey || event.metaKey || event.altKey) return;
  if (modifierKeys.has(event.key) || isTyping(event.target) || document.querySelector("dialog:modal")) return;

  const bindings = collect().flatMap((shortcut) => shortcut.keys.map((keys) => ({ keys, run: shortcut.run })));
  const earlier = pendingKeys;
  clearPending();

  for (const sequence of earlier ? [`${earlier} ${event.key}`, event.key] : [event.key]) {
    const match = bindings.find((binding) => binding.keys === sequence);
    if (match) {
      event.preventDefault();
      match.run();
      return;
    }
    if (bindings.some((binding) => binding.keys.startsWith(`${sequence} `))) {
      pendingKeys = sequence;
      pendingTimer = window.setTimeout(clearPending, sequenceTimeoutMs);
      return;
    }
  }
}

export function useKeyboard() {
  useEffect(() => {
    document.addEventListener("keydown", handleKeyDown);
    return () => {
      document.removeEventListener("keydown", handleKeyDown);
      clearPending();
    };
  }, []);
}
