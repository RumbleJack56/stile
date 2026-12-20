import { Session } from "./api";
import { ActivityKind, activityKind, useActivity, useNow } from "./activity";
import { Time } from "./Time";

const clockTickMs = 60_000;

export function useSessionActivity(projectId: string, session: Pick<Session, "id" | "activity">) {
  const activity = useActivity(projectId, session.id, session.activity);
  const kind = activityKind(activity, useNow(clockTickMs));
  return { activity, kind };
}

export function ActivityMark({ projectId, session }: { projectId: string; session: Pick<Session, "id" | "activity"> }) {
  const { kind } = useSessionActivity(projectId, session);
  if (kind !== "working") return null;
  return (
    <span className="activity-mark" title="Agent working">
      <span className="activity-spinner" aria-hidden="true" />
      <span className="sr-only">Agent working</span>
    </span>
  );
}

export function ActivityTag({ projectId, session }: { projectId: string; session: Pick<Session, "id" | "activity"> }) {
  const { kind } = useSessionActivity(projectId, session);
  if (kind !== "working") return null;
  return (
    <span className="tag working-tag">
      <span className="activity-spinner" aria-hidden="true" />
      Agent working
    </span>
  );
}

const headlines: Record<ActivityKind, string> = {
  working: "Agent working",
  stalled: "Agent quiet for a while",
  idle: "Agent idle",
  none: "No agent has reported in yet",
};

export function ActivityStatus({ projectId, session }: { projectId: string; session: Pick<Session, "id" | "activity"> }) {
  const { activity, kind } = useSessionActivity(projectId, session);
  const since = activity.since;
  return (
    <p className="activity" data-kind={kind} role="status">
      <span className="activity-dot" aria-hidden="true" />
      <span className="activity-headline">{headlines[kind]}</span>
      {kind === "working" && activity.note && <span className="activity-note" title={activity.note}>{activity.note}</span>}
      {since && kind !== "none" && (
        <span className="activity-since">
          {kind === "idle" ? "since " : "started "}
          <Time iso={since} />
        </span>
      )}
    </p>
  );
}
