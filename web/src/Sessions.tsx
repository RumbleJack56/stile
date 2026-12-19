import { Link } from "@tanstack/react-router";
import { Project, Session } from "./api";
import { PageHeading, useDocumentTitle } from "./Page";
import { Time } from "./Time";

export function Sessions({ project, sessions }: { project: Project; sessions: Session[] }) {
  useDocumentTitle(`Sessions | ${project.name} - Stile`);

  return (
    <section>
      <PageHeading>Sessions</PageHeading>
      {sessions.length === 0 ? (
        <div className="empty">
          <p className="empty-title">No sessions yet</p>
          <p className="muted">A session is one task for your agent, in its own branch and worktree.</p>
          <Link className="button" to="/p/$projectId" params={{ projectId: project.id }}>
            Create a session
          </Link>
        </div>
      ) : (
        <ul className="sessions">
          {sessions.map((session) => (
            <li key={session.id}>
              <Link className="card" to="/p/$projectId/s/$sessionId" params={{ projectId: project.id, sessionId: session.id }}>
                <span className="card-title">{session.title}</span>
                <span className="card-meta">
                  {session.created_at && <Time iso={session.created_at} />}
                  <code className="chip">{session.branch}</code>
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
