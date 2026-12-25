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
const retryMs = 1000;
const lostAfterMs = 3000;

let source: EventSource | null = null;
let watched = "";
let refresh: () => void = () => {};
let refreshTimer = 0;
let connectTimer = 0;
let retryTimer = 0;
let lostTimer = 0;
let dropped = false;
let lost = false;

function setLost(next: boolean) {
  clearTimeout(lostTimer);
  lostTimer = 0;
  lost = next;
  listeners.forEach((listener) => listener());
}

export function useStreamLost(): boolean {
  return useSyncExternalStore(subscribe, () => lost);
}

function scheduleRefresh() {
  clearTimeout(refreshTimer);
  refreshTimer = window.setTimeout(refresh, refreshDelayMs);
}

function connect() {
  source?.close();
  clearTimeout(retryTimer);
  if (document.hidden) {
    dropped = true;
    clearTimeout(lostTimer);
    lostTimer = 0;
    return;
  }
  source = new EventSource(watched ? `/api/events?watch=${encodeURIComponent(watched)}` : "/api/events");
  source.addEventListener("error", () => {
    dropped = true;
    source?.close();
    retryTimer = window.setTimeout(connect, retryMs);
    lostTimer ||= window.setTimeout(() => setLost(true), lostAfterMs);
  });
  source.addEventListener("open", () => {
    setLost(false);
    if (dropped) {
      live.clear();
      scheduleRefresh();
    }
    dropped = false;
  });
  source.addEventListener("activity", (message) => {
    const update = JSON.parse((message as MessageEvent<string>).data) as Update;
    const previous = live.get(keyFor(update.project, update.session));
    record(update);
    if (!previous || previous.state !== update.activity.state || previous.since !== update.activity.since) scheduleRefresh();
  });
  source.addEventListener("changed", scheduleRefresh);
  source.addEventListener("standing", scheduleRefresh);
}

function scheduleConnect() {
  clearTimeout(connectTimer);
  connectTimer = window.setTimeout(connect, 0);
}

export function startActivityStream(onChange: () => void) {
  refresh = onChange;
  document.addEventListener("visibilitychange", connect);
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

export type ActivityKind = "working" | "stalled" | "stopped" | "idle" | "none";

export function activityKind(activity: Activity, now: number): ActivityKind {
  if (activity.state === "stopped") return "stopped";
  if (activity.state === "working") return now - lastHeard(activity) > stalledAfterMs ? "stalled" : "working";
  return activity.since ? "idle" : "none";
}
