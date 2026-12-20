import { Link } from "@tanstack/react-router";
import { ProjectSummary } from "./api";
import { Icon } from "./Icons";
import logoUrl from "./assets/logo.webp";
import { Page, PageHeading, useDocumentTitle } from "./Page";
import { Time } from "./Time";

function sessionsText(count: number): string {
  return count === 1 ? "1 session" : `${count} sessions`;
}

function ProjectCard({ project }: { project: ProjectSummary }) {
  const destination = project.sessions > 0 ? "/p/$projectId/sessions" : "/p/$projectId";
  return (
    <Link className="card project-card" to={destination} params={{ projectId: project.id }}>
      <span className="card-title">
        <Icon name="folder" size={18} />
        {project.name}
        {project.working > 0 && (
          <span className="tag working-tag">
            <span className="activity-spinner" aria-hidden="true" />
            {project.working === 1 ? "1 agent working" : `${project.working} agents working`}
          </span>
        )}
        {project.missing && <span className="tag warn-tag">Folder not found</span>}
      </span>
      <code className="card-path">{project.path}</code>
      <span className="card-meta">
        <span>{sessionsText(project.sessions)}</span>
        <span>
          Active <Time iso={project.last_active} />
        </span>
      </span>
      <span className="card-go" aria-hidden="true">
        <Icon name="right" />
      </span>
    </Link>
  );
}

export function Home({ projects }: { projects: ProjectSummary[] }) {
  useDocumentTitle("Projects | Stile");

  if (projects.length === 0) {
    return (
      <Page narrow>
        <div className="hero">
          <img src={logoUrl} alt="" width="180" height="203" className="hero-mark" />
          <PageHeading>No projects yet</PageHeading>
          <p className="muted">
            Run <code>stile open</code> inside a git repo to add it here.
          </p>
        </div>
      </Page>
    );
  }

  return (
    <Page narrow>
      <section>
        <PageHeading>Projects</PageHeading>
        <p className="muted lead">
          Most recently active first. Run <code>stile open</code> in a repo to add it.
        </p>
        <ul className="sessions">
          {projects.map((project, index) => (
            <li key={project.id} style={{ "--i": Math.min(index, 8) } as React.CSSProperties}>
              <ProjectCard project={project} />
            </li>
          ))}
        </ul>
      </section>
    </Page>
  );
}
