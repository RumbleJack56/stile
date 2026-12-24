import { Link } from "@tanstack/react-router";
import { ActivityMark } from "./Activity";
import { Session } from "./api";
import { Time } from "./Time";

export function SessionTile({ projectId, session }: { projectId: string; session: Session }) {
  const when = session.last_active ?? session.created_at;
  return (
    <Link className="tile" to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId: session.id }}>
      <span className="tile-text">
        <span className="tile-title">{session.title}</span>
        {(session.damaged || session.brief) && <span className={session.damaged ? "tile-brief tile-damage" : "tile-brief"}>{session.damaged || session.brief}</span>}
      </span>
      <span className="tile-foot">
        <ActivityMark projectId={projectId} session={session} />
        {when && <Time iso={when} />}
      </span>
    </Link>
  );
}
