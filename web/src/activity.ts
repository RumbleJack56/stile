import { useEffect, useState, useSyncExternalStore } from "react";
import { Activity } from "./api";

export const stalledAfterMs = 15 * 60 * 1000;

type Update = { project: string; session: string; activity: Activity };

const live = new Map<string, Activity>();
const listeners = new Set<() => void>();
let version = 0;

function keyFor(project: string, session: string): string {
  return `${project}/${session}`;
}

function lastHeard(activity: Activity): number {
  return Date.parse(activity.last_seen ?? activity.since ?? "") || 0;
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function record(update: Update) {
  live.set(keyFor(update.project, update.session), update.activity);
  version += 1;
  listeners.forEach((listener) => listener());
}

export function useActivity(project: string, session: string, loaded: Activity): Activity {
  useSyncExternalStore(subscribe, () => version);
  const streamed = live.get(keyFor(project, session));
  return streamed && lastHeard(streamed) >= lastHeard(loaded) ? streamed : loaded;
}

const refreshDelayMs = 150;

let source: EventSource | null = null;
let watched = "";
let refresh: (scope: RefreshScope) => void = () => {};
let refreshTimer = 0;
let pendingScope: RefreshScope = "session";
let connectTimer = 0;
let dropped = false;

export type RefreshScope = "session" | "everything";

function scheduleRefresh(scope: RefreshScope) {
  if (scope === "everything") pendingScope = scope;
  clearTimeout(refreshTimer);
  refreshTimer = window.setTimeout(() => {
    const scopeToRefresh = pendingScope;
    pendingScope = "session";
    refresh(scopeToRefresh);
  }, refreshDelayMs);
}

function connect() {
  source?.close();
  source = new EventSource(watched ? `/api/events?watch=${encodeURIComponent(watched)}` : "/api/events");
  source.addEventListener("error", () => {
    dropped = true;
  });
  source.addEventListener("open", () => {
    if (dropped) scheduleRefresh("everything");
    dropped = false;
  });
  source.addEventListener("activity", (message) => {
    const update = JSON.parse((message as MessageEvent<string>).data) as Update;
    const previous = live.get(keyFor(update.project, update.session));
    record(update);
    if (!previous || previous.state !== update.activity.state || previous.since !== update.activity.since) scheduleRefresh("everything");
  });
  source.addEventListener("changed", () => scheduleRefresh("session"));
}

function scheduleConnect() {
  clearTimeout(connectTimer);
  connectTimer = window.setTimeout(connect, 0);
}

export function startActivityStream(onChange: (scope: RefreshScope) => void) {
  refresh = onChange;
  connect();
}

export function useWatchedSession(project: string, session: string | undefined) {
  useEffect(() => {
    if (!session) return;
    watched = keyFor(project, session);
    scheduleConnect();
    return () => {
      watched = "";
      scheduleConnect();
    };
  }, [project, session]);
}

export function useNow(intervalMs: number): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), intervalMs);
    return () => window.clearInterval(timer);
  }, [intervalMs]);
  return now;
}

export type ActivityKind = "working" | "stalled" | "idle" | "none";

export function activityKind(activity: Activity, now: number): ActivityKind {
  if (activity.state === "working") return now - lastHeard(activity) > stalledAfterMs ? "stalled" : "working";
  return activity.since ? "idle" : "none";
}
