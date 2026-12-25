import { Link, useNavigate } from "@tanstack/react-router";
import { useState } from "react";
import { ActivityMark, useSessionActivity } from "./Activity";
import { activityKind } from "./activity";
import { ProjectSummary, Session } from "./api";
import markUrl from "./assets/mark.webp";
import { Command } from "./GetStarted";
import { Icon } from "./Icons";
import { KeyHint } from "./KeyHint";
import { useShortcuts } from "./keys";
import { Page, PageHeading, useDocumentTitle } from "./Page";
import { usePaletteItems } from "./palette";
import { Popover } from "./Popover";
import { ProjectPicker } from "./ProjectPicker";
import { Time } from "./Time";

const sessionsShown = 3;

type Recent = { project: ProjectSummary; session: Session };

const sessionLink = ({ project, session }: Recent) => ({ to: "/p/$projectId/s/$sessionId", params: { projectId: project.id, sessionId: session.id } }) as const;

function latestSessions(projects: ProjectSummary[]): Recent[] {
  const working = ({ session }: Recent) => Number(activityKind(session.activity, Date.now()) === "working");
  const active = ({ session }: Recent) => session.last_active ?? "";
  return projects
    .filter((project) => !project.missing)
    .flatMap((project) => project.recent.map((session) => ({ project, session })))
    .sort((a, b) => working(b) - working(a) || active(b).localeCompare(active(a)))
    .slice(0, sessionsShown);
}

function RecentSession({ recent, latest }: { recent: Recent; latest: boolean }) {
  const { project, session } = recent;
  const { activity } = useSessionActivity(project.id, session);
  const note = activity.state === "idle" ? "" : activity.note;
  return (
    <li className={latest ? "recent latest" : "recent"}>
      <span className="recent-text">
        <Link className="recent-title" {...sessionLink(recent)}>
          {session.title}
        </Link>
        <span className="recent-facts">
          <span className="recent-project">{project.name}</span>
          <ActivityMark projectId={project.id} session={session} />
          {session.last_active && <Time iso={session.last_active} />}
        </span>
        {latest && (note || session.brief) && <span className="recent-note">{note || session.brief}</span>}
      </span>
      {latest ? (
        <Link className="button" {...sessionLink(recent)}>
          Continue <KeyHint action="next-step" />
        </Link>
      ) : (
        <Icon name="right" size={16} />
      )}
    </li>
  );
}

function greeting(hour: number): string {
  if (hour >= 5 && hour < 12) return "Good morning.";
  if (hour >= 12 && hour < 17) return "Good afternoon.";
  return "Good evening.";
}

const welcomes: (() => string)[] = [
  () => greeting(new Date().getHours()),
  () => "Take your time. The code will wait.",
  () => "Pull up a chair and stay a while.",
  () => "Fresh hunks, served warm.",
  () => "Grab a coffee. We'll read it together.",
];

export function Home({ projects }: { projects: ProjectSummary[] }) {
  const [message] = useState(() => welcomes[Math.floor(Math.random() * welcomes.length)]());
  const navigate = useNavigate();
  const recents = latestSessions(projects);
  const present = projects.filter((project) => !project.missing);
  useDocumentTitle("Stile");
  useShortcuts(recents.length > 0 ? [{ id: "next-step", run: () => navigate(sessionLink(recents[0])) }] : []);
  usePaletteItems(
    projects.map((project) => ({ id: `project-${project.id}`, group: "Go to", label: project.name, icon: "folder", run: () => navigate({ to: "/p/$projectId/sessions", params: { projectId: project.id } }) })),
  );

  if (projects.length === 0) {
    return (
      <Page narrow>
        <div className="hero">
          <img src={markUrl} alt="" width="175" height="155" className="hero-mark" />
          <PageHeading>No projects yet</PageHeading>
          <p className="muted">
            Run <code>stile open</code> inside a git repo to add it here.
          </p>
        </div>
      </Page>
    );
  }

  const startTrigger = recents.length > 0 ? "secondary" : "button";
  return (
    <Page>
      <div className="home">
        <header className="welcome">
          <img src={markUrl} alt="" width="175" height="155" className="welcome-mark" />
          <PageHeading>{message}</PageHeading>
        </header>
        {recents.length > 0 && (
          <ul className="recents" aria-label="Latest sessions">
            {recents.map((recent, index) => (
              <RecentSession key={recent.session.id} recent={recent} latest={index === 0} />
            ))}
          </ul>
        )}
        <div className="home-actions">
          {present.length > 0 && <ProjectPicker projects={present} to="/p/$projectId" icon="plus" label="Start new session" trigger={startTrigger} />}
          <ProjectPicker projects={projects} to="/p/$projectId/sessions" icon="folder" label="Open project" />
          <Popover icon="help" label="Don't see your project?" className="help-pop">
            <p className="pop-title">Don't see your project?</p>
            <p className="muted">Run this in its git repo.</p>
            <Command text="stile open" />
          </Popover>
        </div>
      </div>
    </Page>
  );
}
