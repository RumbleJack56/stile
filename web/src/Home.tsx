import { Link } from "@tanstack/react-router";
import { ProjectSummary } from "./api";
import { CopyButton } from "./CopyButton";
import { Icon } from "./Icons";
import logoUrl from "./assets/logo.webp";
import { Page, PageHeading, useDocumentTitle } from "./Page";
import { Popover } from "./Popover";
import { SessionTile } from "./SessionTile";
import { Time } from "./Time";

function ProjectDetails({ project }: { project: ProjectSummary }) {
  return (
    <Popover icon="info" label={`About ${project.name}`} className="details-pop">
      <p className="pop-title">{project.name}</p>
      <dl className="facts">
        <dt>Folder</dt>
        <dd>
          <code>{project.path}</code>
        </dd>
        <dt>Sessions</dt>
        <dd>{project.sessions}</dd>
        <dt>Last active</dt>
        <dd>
          <Time iso={project.last_active} />
        </dd>
      </dl>
      {project.missing && <p className="pop-warn">This folder is gone. Run stile open where the repo lives now.</p>}
      <div className="pop-actions">
        <CopyButton text={project.path} />
        <Link className="button small" to="/p/$projectId" params={{ projectId: project.id }}>
          New session
        </Link>
      </div>
    </Popover>
  );
}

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
        <ProjectDetails project={project} />
        {project.missing && <span className="tag warn-tag">Folder not found</span>}
      </header>
      <ul className="tiles">
        {project.recent.map((session) => (
          <li key={session.id}>
            <SessionTile projectId={project.id} session={session} />
          </li>
        ))}
        {project.recent.length === 0 && (
          <li>
            <Link className="tile tile-new" to="/p/$projectId" params={{ projectId: project.id }}>
              <Icon name="plus" size={16} />
              New session
            </Link>
          </li>
        )}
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
    <Page>
      <div className="home">
        <div className="sr-only">
          <PageHeading>Projects</PageHeading>
        </div>
        {projects.map((project, index) => (
          <div key={project.id} style={{ "--i": Math.min(index, 8) } as React.CSSProperties} className="home-item">
            <ProjectGroup project={project} />
          </div>
        ))}
      </div>
    </Page>
  );
}
