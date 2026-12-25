import { useCallback, useSyncExternalStore } from "react";

const listeners = new Set<() => void>();

export function readPref(key: string, fallback: string): string {
  try {
    return localStorage.getItem(key) ?? fallback;
  } catch {
    return fallback;
  }
}

export function writePref(key: string, value: string) {
  try {
    localStorage.setItem(key, value);
  } catch {
    return;
  } finally {
    listeners.forEach((listener) => listener());
  }
}

export function clearPref(key: string) {
  try {
    localStorage.removeItem(key);
  } catch {
    return;
  } finally {
    listeners.forEach((listener) => listener());
  }
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  window.addEventListener("storage", listener);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", listener);
  };
}

export function usePref<Value extends string>(key: string, fallback: Value): [Value, (value: Value) => void] {
  const value = useSyncExternalStore(subscribe, () => readPref(key, fallback)) as Value;
  const set = useCallback((next: Value) => writePref(key, next), [key]);
  return [value, set];
}

export type Theme = "system" | "light" | "dark";
export type Motion = "system" | "reduced";

export const themeKey = "stile.theme";
export const motionKey = "stile.motion";
export const railKey = "stile.rail";
export const panelKey = "stile.panel";
export const railWidthKey = "stile.railWidth";
export const panelWidthKey = "stile.panelWidth";
export const sessionsOpenKey = "stile.sessionsOpen";
export const projectsOpenKey = "stile.projectsOpen";
export const keysKey = "stile.keys";
export const codeFontKey = "stile.codeFont";
export const reviewModeKey = "stile.reviewMode";
export const applyStrategyKey = "stile.applyStrategy";

const darkQuery = "(prefers-color-scheme: dark)";

function resolveTheme(theme: Theme): "light" | "dark" {
  if (theme === "system") return matchMedia(darkQuery).matches ? "dark" : "light";
  return theme;
}

export function applyTheme(theme: Theme) {
  document.documentElement.dataset.theme = resolveTheme(theme);
}

export function applyMotion(motion: Motion) {
  document.documentElement.dataset.motion = motion;
}

export function changeTheme(theme: Theme) {
  const change = () => {
    applyTheme(theme);
    writePref(themeKey, theme);
  };
  const reduced = document.documentElement.dataset.motion === "reduced" || matchMedia("(prefers-reduced-motion: reduce)").matches;
  if (reduced || !document.startViewTransition) {
    change();
    return;
  }
  const transition = document.startViewTransition(change);
  transition.ready.catch(() => {});
  transition.finished.catch(() => {});
}

export function nextTheme(theme: Theme): Theme {
  const order: Theme[] = ["system", "light", "dark"];
  return order[(order.indexOf(theme) + 1) % order.length];
}

export function changeMotion(motion: Motion) {
  applyMotion(motion);
  writePref(motionKey, motion);
}

export function usePixelPref(key: string, fallback: number, min: number, max: number): [number, (value: number) => void] {
  const [stored, setStored] = usePref<string>(key, String(fallback));
  const parsed = Number(stored);
  const value = Number.isFinite(parsed) ? Math.min(max, Math.max(min, parsed)) : fallback;
  const set = useCallback((next: number) => setStored(String(Math.round(Math.min(max, Math.max(min, next))))), [setStored, min, max]);
  return [value, set];
}

const systemMono = 'ui-monospace, "SF Mono", Menlo, Consolas, monospace';

export function applyCodeFont(name: string) {
  const family = name.replace(/["\\;{}]/g, "").trim();
  if (family) document.documentElement.style.setProperty("--mono", `"${family}", ${systemMono}`);
  else document.documentElement.style.removeProperty("--mono");
}

export function changeCodeFont(name: string) {
  applyCodeFont(name);
  if (name.trim()) writePref(codeFontKey, name);
  else clearPref(codeFontKey);
}

function applyStoredPrefs() {
  applyCodeFont(readPref(codeFontKey, ""));
  applyTheme(readPref(themeKey, "system") as Theme);
  applyMotion(readPref(motionKey, "system") as Motion);
}

export function startPrefs() {
  applyStoredPrefs();
  window.addEventListener("storage", applyStoredPrefs);
  matchMedia(darkQuery).addEventListener("change", applyStoredPrefs);
}
