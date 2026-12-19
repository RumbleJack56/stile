import { Link } from "@tanstack/react-router";
import { Project, Session } from "./api";
import { CopyButton } from "./CopyButton";
import { PageHeading, useDocumentTitle } from "./Page";
import { Time } from "./Time";

export function SessionPage({ project, sessions, sessionId }: { project: Project; sessions: Session[]; sessionId: string }) {
  const session = sessions.find((candidate) => candidate.id === sessionId);
  useDocumentTitle(`${session ? session.title : "Session not found"} | ${project.name} - Stile`);

  if (!session) {
    return (
      <p className="alert" role="alert">
        This project has no session <code>{sessionId}</code>. Pick one from{" "}
        <Link to="/p/$projectId/sessions" params={{ projectId: project.id }}>
          Sessions
        </Link>
        .
      </p>
    );
  }

  return (
    <section>
      <PageHeading>{session.title}</PageHeading>
      <p className="muted subtitle">
        {session.created_at && (
          <>
            Created <Time iso={session.created_at} />
            {" · "}
          </>
        )}
        <code className="chip">{session.branch}</code>
      </p>

      <div className="panel">
        <p className="panel-label">Start your agent in this folder</p>
        <div className="copyable">
          <code className="path">{session.worktree}</code>
          <CopyButton text={session.worktree} />
        </div>
      </div>

      <dl className="details">
        <dt>Base commit</dt>
        <dd title={session.base_commit}>{session.base_commit.slice(0, 10)}</dd>
        <dt>Session</dt>
        <dd>{session.id}</dd>
      </dl>

      <div className="empty">
        <p className="empty-title">Nothing to review yet</p>
        <p className="muted">Reviewing the agent's commits is not built yet. For now this page gives you the worktree.</p>
      </div>
    </section>
  );
}
