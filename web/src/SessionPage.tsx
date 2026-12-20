import { Link } from "@tanstack/react-router";
import { useWatchedSession } from "./activity";
import { ActivityStatus } from "./Activity";
import { Project, SessionDetail } from "./api";
import { copyToClipboard } from "./CopyButton";
import { GetStarted, useStartCommand } from "./GetStarted";
import { useShortcuts } from "./keys";
import { Page, PageHeading, useDocumentTitle } from "./Page";
import { viewLabel } from "./diffLines";
import { Review } from "./Review";
import { Time } from "./Time";

export function SessionPage({ project, session, sessionId }: { project: Project; session: SessionDetail | null; sessionId: string }) {
  useWatchedSession(project.id, session?.id);
  const startCommand = useStartCommand(session?.worktree ?? "");
  useShortcuts(session ? [{ id: "copy-start", run: () => copyToClipboard(startCommand, true) }] : []);
  useDocumentTitle(session ? `${session.title}: ${viewLabel(session)} | ${project.name} - Stile` : `Session not found | ${project.name} - Stile`);

  if (!session) {
    return (
      <Page narrow>
        <PageHeading>Session not found</PageHeading>
        <p className="alert" role="alert">
          This project has no session <code>{sessionId}</code>. Pick one from{" "}
          <Link to="/p/$projectId/sessions" params={{ projectId: project.id }}>
            Sessions
          </Link>
          .
        </p>
      </Page>
    );
  }

  return (
    <Page>
      <section className="session">
        <header className="session-head">
          <div className="session-title">
            <PageHeading>{session.title}</PageHeading>
            <p className="muted subtitle">
              {session.created_at && (
                <>
                  Created <Time iso={session.created_at} />
                  {" · "}
                </>
              )}
              <code className="chip">{session.branch}</code>
              {" · "}
              <span title={session.base_commit}>
                base <code>{session.base_commit.slice(0, 7)}</code>
              </span>
            </p>
          </div>
          <ActivityStatus projectId={project.id} session={session} />
          <GetStarted worktree={session.worktree} started={session.commits.length > 0 || session.uncommitted.files > 0 || Boolean(session.activity.since)} />
        </header>
        <Review session={session} projectId={project.id} />
      </section>
    </Page>
  );
}
