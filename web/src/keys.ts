import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { ActionId, actions, bindingFor, groups, useBindings } from "./keymap";

export type Shortcut = { id: ActionId; run: () => void; once?: boolean };

export type ResolvedShortcut = Shortcut & { group: (typeof groups)[number]; label: string; keys: string };

type Registration = { shortcuts: Shortcut[] };

const sequenceTimeoutMs = 1200;
const modifierKeys = new Set(["Shift", "Control", "Alt", "AltGraph", "Meta", "CapsLock"]);
const registrations = new Set<Registration>();
const listeners = new Set<() => void>();
let snapshot: Shortcut[] = [];
let pendingKeys = "";
let pendingTimer = 0;

function collect(): Shortcut[] {
  return [...registrations].flatMap((registration) => registration.shortcuts);
}

function publish() {
  snapshot = collect();
  listeners.forEach((listener) => listener());
}

export function runShortcut(id: ActionId) {
  collect()
    .find((shortcut) => shortcut.id === id)
    ?.run();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function useRegisteredShortcuts(): ResolvedShortcut[] {
  const registered = useSyncExternalStore(subscribe, () => snapshot);
  const binding = useBindings();
  return useMemo(
    () =>
      registered
        .map((shortcut) => ({ ...shortcut, group: actions[shortcut.id].group, label: actions[shortcut.id].label, keys: binding(shortcut.id) }))
        .sort((first, second) => groups.indexOf(first.group) - groups.indexOf(second.group)),
    [registered, binding],
  );
}

export function useShortcuts(shortcuts: Shortcut[]) {
  const [registration] = useState<Registration>({ shortcuts });
  registration.shortcuts = shortcuts;
  const signature = shortcuts.map((shortcut) => shortcut.id).join(";");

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

function handleChord(event: KeyboardEvent) {
  if (event.altKey || document.querySelector("dialog:modal")) return;
  const chord = `Mod+${event.key.toLowerCase()}`;
  const match = collect().find((shortcut) => bindingFor(shortcut.id) === chord);
  if (!match) return;
  event.preventDefault();
  match.run();
}

function handleKeyDown(event: KeyboardEvent) {
  if (event.defaultPrevented || event.isComposing) return;
  if (event.ctrlKey || event.metaKey) {
    handleChord(event);
    return;
  }
  if (event.altKey) return;
  if (modifierKeys.has(event.key) || isTyping(event.target) || document.querySelector("dialog:modal")) return;
  if (event.key === "Enter" && ((event.target instanceof Element && event.target.closest("a, button, summary, [role=button]")) || document.querySelector(".pop:popover-open"))) return;

  const bindings = collect().map((shortcut) => ({ ...shortcut, keys: bindingFor(shortcut.id) }));
  const earlier = pendingKeys;
  clearPending();

  for (const sequence of earlier ? [`${earlier} ${event.key}`, event.key] : [event.key]) {
    const match = bindings.find((binding) => binding.keys === sequence);
    if (match) {
      event.preventDefault();
      if (!(match.once && event.repeat)) match.run();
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
