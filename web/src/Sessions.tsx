import { Link } from "@tanstack/react-router";
import { Project, Session } from "./api";
import { Icon } from "./Icons";
import { Page, PageHeading, useDocumentTitle } from "./Page";
import { SessionTile } from "./SessionTile";

export function Sessions({ project, sessions }: { project: Project; sessions: Session[] }) {
  useDocumentTitle(`Sessions | ${project.name} - Stile`);
  const byRecency = [...sessions].sort((a, b) => (b.last_active ?? "").localeCompare(a.last_active ?? ""));
  const archived = byRecency.filter((session) => session.archived);
  const tiles = (list: Session[]) => (
    <ul className="tiles">
      {list.map((session, index) => (
        <li key={session.id} style={{ "--i": Math.min(index, 8) } as React.CSSProperties}>
          <SessionTile projectId={project.id} session={session} />
        </li>
      ))}
    </ul>
  );

  return (
    <Page>
      <section className="sessions-page">
        <div className="page-head">
          <PageHeading>Sessions</PageHeading>
          {sessions.length > 0 && (
            <Link className="button small" to="/p/$projectId" params={{ projectId: project.id }}>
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
          <>
            {tiles(byRecency.filter((session) => !session.archived))}
            {archived.length > 0 && (
              <details className="archived-fold">
                <summary>Archived ({archived.length})</summary>
                {tiles(archived)}
              </details>
            )}
          </>
        )}
      </section>
    </Page>
  );
}
