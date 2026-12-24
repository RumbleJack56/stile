import { Link, useRouter } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { ProjectSummary } from "./api";
import { Icon } from "./Icons";
import markUrl from "./assets/mark.webp";
import { Page, PageHeading, useDocumentTitle } from "./Page";
import { SessionTile } from "./SessionTile";

function ProjectGroup({ project }: { project: ProjectSummary }) {
  const hidden = project.sessions - project.recent.length;
  const titleId = `project-${project.id}`;
  return (
    <section className="project-group" aria-labelledby={titleId}>
      <header className="project-head">
        <h2 id={titleId}>
          <Link to="/p/$projectId/sessions" params={{ projectId: project.id }} title={project.path}>
            {project.name}
          </Link>
        </h2>
        {project.missing ? (
          <>
            <span className="tag warn-tag">Folder not found</span>
            <span className="project-gone">
              Run <code>stile open</code> where the repo lives now.
            </span>
          </>
        ) : (
          <Link className="icon-button small" to="/p/$projectId" params={{ projectId: project.id }} title={`New session in ${project.name}`} aria-label={`New session in ${project.name}`}>
            <Icon name="plus" size={16} />
          </Link>
        )}
      </header>
      <ul className="tiles">
        {project.recent.map((session) => (
          <li key={session.id}>
            <SessionTile projectId={project.id} session={session} />
          </li>
        ))}
      </ul>
      {hidden > 0 && (
        <Link className="more" to="/p/$projectId/sessions" params={{ projectId: project.id }}>
          {hidden} more
          <Icon name="right" size={14} />
        </Link>
      )}
    </section>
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

const countRefreshMs = 60_000;

function Welcome({ projects }: { projects: ProjectSummary[] }) {
  const [message] = useState(() => welcomes[Math.floor(Math.random() * welcomes.length)]());
  const working = projects.reduce((sum, project) => sum + project.working, 0);
  const router = useRouter();

  useEffect(() => {
    if (working === 0) return;
    const timer = window.setInterval(() => router.invalidate(), countRefreshMs);
    return () => clearInterval(timer);
  }, [working > 0]);

  return (
    <header className="welcome">
      <img src={markUrl} alt="" width="175" height="155" className="welcome-mark" />
      <div>
        <PageHeading>{message}</PageHeading>
        {working > 0 && (
          <p className="welcome-working num">
            {working} {working === 1 ? "agent" : "agents"} working
          </p>
        )}
      </div>
    </header>
  );
}

export function Home({ projects }: { projects: ProjectSummary[] }) {
  useDocumentTitle("Projects | Stile");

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

  return (
    <Page>
      <div className="home">
        <Welcome projects={projects} />
        {projects.map((project, index) => (
          <div key={project.id} style={{ "--i": Math.min(index, 8) } as React.CSSProperties} className="home-item">
            <ProjectGroup project={project} />
          </div>
        ))}
      </div>
    </Page>
  );
}
