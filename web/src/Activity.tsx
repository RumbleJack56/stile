import { Session, Sync } from "./api";
import { ActivityKind, activityKind, useActivity, useNow } from "./activity";
import { Icon } from "./Icons";
import { Time } from "./Time";

const clockTickMs = 60_000;

export function useSessionActivity(projectId: string, session: Pick<Session, "id" | "activity">) {
  const activity = useActivity(projectId, session.id, session.activity);
  const kind = activityKind(activity, useNow(clockTickMs));
  return { activity, kind };
}

export function conflictLabel({ branch, files = [] }: Sync): string {
  const more = files.length > 1 ? ` and ${files.length - 1} more` : "";
  return `Conflicts with ${branch}${files.length > 0 ? ` in ${files[0]}${more}` : ""}`;
}

export function syncingLabel({ busy, stuck }: Sync): string {
  if (busy) return "git is still working on an update";
  return stuck ? "An update cannot go on: cancel it" : "An update is waiting for the agent";
}

export function ActivityMark({ projectId, session }: { projectId: string; session: Pick<Session, "id" | "activity" | "damaged" | "sync"> }) {
  const { kind } = useSessionActivity(projectId, session);
  const mark = session.damaged
    ? { kind: "damaged", label: session.damaged, word: "Damaged", icon: "warning" as const }
    : kind === "stopped"
      ? { kind, label: "Agent stopped", word: "Stopped", icon: "stopped" as const }
      : session.sync?.state === "needed"
        ? { kind: "sync", label: conflictLabel(session.sync), word: "Conflicts", icon: "conflict" as const }
        : session.sync?.state === "syncing"
          ? { kind: "syncing", label: syncingLabel(session.sync), word: "Syncing", icon: "refresh" as const }
          : session.sync?.state === "untested" && kind !== "working"
            ? { kind: "untested", label: "Not re-tested since the update", word: "Not re-tested", icon: "refresh" as const }
            : null;
  if (mark) {
    return (
      <span className="activity-mark" data-kind={mark.kind} role="img" aria-label={mark.label} title={mark.label}>
        <Icon name={mark.icon} size={14} />
        <span className="activity-mark-label">{mark.word}</span>
      </span>
    );
  }
  if (kind !== "working") return null;
  return (
    <span className="activity-mark" title="Agent working">
      <span className="activity-spinner" aria-hidden="true" />
      <span className="sr-only">Agent working</span>
    </span>
  );
}

const headlines: Record<ActivityKind, string> = {
  working: "Agent working",
  stalled: "Agent quiet for a while",
  stopped: "Agent stopped",
  idle: "Agent idle",
  none: "No agent has reported in yet",
};

const timeLabels: Partial<Record<ActivityKind, string>> = {
  working: "started",
  stalled: "started",
  stopped: "last heard",
  idle: "since",
};

export function ActivityStatus({ projectId, session }: { projectId: string; session: Pick<Session, "id" | "activity"> }) {
  const { activity, kind } = useSessionActivity(projectId, session);
  const agents = activity.agents?.length ?? 0;
  const shared = kind === "working" && agents > 1;
  const note = shared ? "They can overwrite each other's files" : activity.note;
  const time = kind === "stopped" ? activity.last_seen : activity.since;
  return (
    <p className="activity" data-kind={shared ? "shared" : kind} role="status" title={note || undefined}>
      {kind === "stopped" ? <Icon name="stopped" size={14} /> : <span className="activity-dot" aria-hidden="true" />}
      <span className="activity-headline">{shared ? `${agents} agents working` : headlines[kind]}</span>
      {(kind === "working" || kind === "stopped") && note && <span className="activity-note">{note}</span>}
      {time && timeLabels[kind] && (
        <span className="activity-since">
          {timeLabels[kind]} <Time iso={time} />
        </span>
      )}
    </p>
  );
}
