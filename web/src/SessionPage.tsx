import { Link } from "@tanstack/react-router";
import { useWatchedSession } from "./activity";
import { ActivityStatus } from "./Activity";
import { Brief } from "./Brief";
import { Project, SessionDetail, SessionOverview } from "./api";
import { copyToClipboard } from "./CopyButton";
import { GetStarted, StartAgentButton, useStartCommand } from "./GetStarted";
import { useShortcuts } from "./keys";
import { Page, PageHeading, useDocumentTitle } from "./Page";
import { viewLabel } from "./diffLines";
import { Popover } from "./Popover";
import { Overview } from "./Overview";
import { Review } from "./Review";
import { Time } from "./Time";

function SessionDetails({ session }: { session: SessionDetail }) {
  return (
    <Popover icon="info" label="Session details" className="details-pop">
      <p className="pop-title">Session details</p>
      <dl className="facts">
        <dt>Branch</dt>
        <dd>
          <code>{session.branch}</code>
        </dd>
        <dt>Base</dt>
        <dd>
          <code title={session.base_commit}>{session.base_commit.slice(0, 7)}</code>
        </dd>
        <dt>Worktree</dt>
        <dd>
          <code>{session.worktree}</code>
        </dd>
        {session.created_at && (
          <>
            <dt>Created</dt>
            <dd>
              <Time iso={session.created_at} />
            </dd>
          </>
        )}
      </dl>
    </Popover>
  );
}

export function SessionPage({
  project,
  session,
  overview,
  replaced,
  sessionId,
}: {
  project: Project;
  session: SessionDetail | null;
  overview: SessionOverview | null;
  replaced?: string;
  sessionId: string;
}) {
  useWatchedSession(project.id, session?.id);
  const startCommand = useStartCommand(project.id, session);
  useShortcuts(session ? [{ id: "copy-start", run: () => copyToClipboard(startCommand, true) }] : []);
  useDocumentTitle(session ? `${session.title}: ${overview ? "Overview" : viewLabel(session)} | ${project.name} - Stile` : `Session not found | ${project.name} - Stile`);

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

  const started = session.commits.length > 0 || session.uncommitted.files > 0 || Boolean(session.activity.since);

  return (
    <Page>
      <section className="session">
        <header className="session-head">
          <div className="session-title">
            <PageHeading>{session.title}</PageHeading>
            <SessionDetails session={session} />
            {started && <StartAgentButton projectId={project.id} session={session} />}
            {started && <ActivityStatus projectId={project.id} session={session} />}
          </div>
          <Brief key={session.id} projectId={project.id} sessionId={session.id} brief={session.brief} started={started} compact={started && !overview} />
        </header>
        {!started && overview ? (
          <GetStarted worktree={session.worktree} />
        ) : overview ? (
          <Overview session={session} overview={overview} projectId={project.id} />
        ) : (
          <Review key={session.id} session={session} projectId={project.id} replaced={replaced} />
        )}
      </section>
    </Page>
  );
}
