import { Link } from "@tanstack/react-router";
import { Project, SessionDetail } from "./api";
import { CopyButton } from "./CopyButton";
import { PageHeading, useDocumentTitle } from "./Page";
import { Commits } from "./Commits";
import { ReviewsList } from "./Comments";
import { Review, viewLabel } from "./Review";
import { Time } from "./Time";

export function SessionPage({ project, session, sessionId }: { project: Project; session: SessionDetail | null; sessionId: string }) {
  useDocumentTitle(session ? `${session.title}: ${viewLabel(session)} | ${project.name} - Stile` : `Session not found | ${project.name} - Stile`);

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
    <section className="session">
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

      <div className="workbench">
        <div className="side">
          <Commits projectId={project.id} session={session} />
          <ReviewsList reviews={session.reviews} />
        </div>
        <Review session={session} projectId={project.id} />
      </div>
    </section>
  );
}
