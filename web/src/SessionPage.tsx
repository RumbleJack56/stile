import { Link } from "@tanstack/react-router";
import { useEffect, useRef } from "react";
import { useWatchedSession } from "./activity";
import { ActivityStatus } from "./Activity";
import { Brief } from "./Brief";
import { Project, SessionDetail, SessionOverview } from "./api";
import { CopyButton, copyToClipboard } from "./CopyButton";
import { DamageCard } from "./DamageCard";
import { GetStarted, StartAgentButton, useStartCommand } from "./GetStarted";
import { useShortcuts } from "./keys";
import { Page, PageHeading, useDocumentTitle } from "./Page";
import { viewLabel } from "./diffLines";
import { Popover } from "./Popover";
import { Overview, processMarkdown } from "./Overview";
import { Review } from "./Review";
import { Time } from "./Time";
import { Update } from "./Update";

function SessionDetails({ session, overview }: { session: SessionDetail; overview: SessionOverview | null }) {
  return (
    <Popover icon="info" label="Session details" className="details-pop">
      <p className="pop-title">Session details</p>
      <dl className="facts">
        {session.archived ? (
          <>
            <dt>Archived</dt>
            <dd>
              <Time iso={session.archived.at} />
            </dd>
          </>
        ) : (
          <>
            <dt>Branch</dt>
            <dd>
              <code>{session.branch}</code>
            </dd>
          </>
        )}
        <dt>Base</dt>
        <dd>
          <code title={session.base_commit}>{session.base_commit.slice(0, 7)}</code>
        </dd>
        {!session.archived && (
          <>
            <dt>Worktree</dt>
            <dd>
              <code>{session.worktree}</code>
            </dd>
          </>
        )}
        {session.created_at && (
          <>
            <dt>Created</dt>
            <dd>
              <Time iso={session.created_at} />
            </dd>
          </>
        )}
      </dl>
      {overview && overview.commits.length > 0 && <CopyButton text={processMarkdown(session, overview)} label="Copy as Markdown" />}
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
  const unusable = Boolean(session?.remove);
  const reviewing = Boolean(session) && !unusable && !overview;
  const wasReviewing = useRef(reviewing);
  useEffect(() => {
    if (wasReviewing.current && !reviewing && document.activeElement === document.body) document.querySelector<HTMLElement>("h1")?.focus();
    wasReviewing.current = reviewing;
  }, [reviewing]);
  const archived = Boolean(session?.archived);
  useShortcuts(session && !unusable && !archived ? [{ id: "copy-start", run: () => copyToClipboard(startCommand, true) }] : []);
  useDocumentTitle(session ? `${session.title}: ${unusable ? "Damaged" : overview ? "Overview" : viewLabel(session)} | ${project.name} - Stile` : `Session not found | ${project.name} - Stile`);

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

  const started = !unusable && (session.commits.length > 0 || session.uncommitted.files > 0 || Boolean(session.activity.since) || Boolean(overview?.apply.applied));

  return (
    <Page>
      <section className="session">
        {!reviewing && (
          <header className="session-head">
            <div className="session-title">
              <PageHeading>{session.title}</PageHeading>
              {!unusable && <SessionDetails session={session} overview={overview} />}
              {started && !archived && <StartAgentButton projectId={project.id} session={session} />}
              {started && !archived && <ActivityStatus projectId={project.id} session={session} />}
            </div>
            {!unusable && <Brief key={session.id} projectId={project.id} sessionId={session.id} brief={session.brief} started={started} archived={archived} />}
          </header>
        )}
        {session.damaged && <DamageCard key={session.id} projectId={project.id} session={session} />}
        {unusable ? null : !started && overview ? (
          <>
            <Update session={session} overview={overview} projectId={project.id} />
            <GetStarted worktree={session.worktree} />
          </>
        ) : overview ? (
          <Overview key={session.id} session={session} overview={overview} projectId={project.id} />
        ) : (
          <Review key={session.id} session={session} projectId={project.id} replaced={replaced} />
        )}
      </section>
    </Page>
  );
}
