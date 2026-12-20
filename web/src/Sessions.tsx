import { Link } from "@tanstack/react-router";
import { ActivityTag } from "./Activity";
import { Project, Session } from "./api";
import { Icon } from "./Icons";
import { Page, PageHeading, useDocumentTitle } from "./Page";
import { Time } from "./Time";

export function Sessions({ project, sessions }: { project: Project; sessions: Session[] }) {
  useDocumentTitle(`Sessions | ${project.name} - Stile`);

  return (
    <Page narrow>
      <section>
        <div className="page-head">
          <PageHeading>Sessions</PageHeading>
          {sessions.length > 0 && (
            <Link className="button" to="/p/$projectId" params={{ projectId: project.id }}>
              <Icon name="plus" size={16} />
              New session
            </Link>
          )}
        </div>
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
            {sessions.map((session, index) => (
              <li key={session.id} style={{ "--i": Math.min(index, 8) } as React.CSSProperties}>
                <Link className="card" to="/p/$projectId/s/$sessionId" params={{ projectId: project.id, sessionId: session.id }}>
                  <span className="card-title">
                    {session.title}
                    <ActivityTag projectId={project.id} session={session} />
                  </span>
                  <span className="card-meta">
                    {session.created_at && <Time iso={session.created_at} />}
                    <code className="chip">{session.branch}</code>
                  </span>
                  <span className="card-go" aria-hidden="true">
                    <Icon name="right" />
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </section>
    </Page>
  );
}
