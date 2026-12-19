import { ErrorComponentProps, Link, Outlet, useLocation } from "@tanstack/react-router";
import { Project } from "./api";
import { useDocumentTitle } from "./Page";

export function Shell() {
  return (
    <main>
      <p className="brand">stile</p>
      <Outlet />
    </main>
  );
}

export function Home() {
  useDocumentTitle("Stile");
  return (
    <>
      <h1>Open a project</h1>
      <p className="muted">Run `stile open` inside a git repo to open its project.</p>
    </>
  );
}

export function ProjectLayout({ project }: { project: Project }) {
  const inSession = useLocation({ select: (location) => location.pathname.startsWith(`/p/${project.id}/s/`) });

  return (
    <>
      <header>
        <h1>{project.name}</h1>
        <p className="muted meta" title={`project id ${project.id}`}>
          {project.path}
        </p>
      </header>
      <nav aria-label="Project">
        <Link to="/p/$projectId" params={{ projectId: project.id }} activeOptions={{ exact: true }}>
          New session
        </Link>
        <Link to="/p/$projectId/sessions" params={{ projectId: project.id }} aria-current={inSession ? "page" : undefined}>
          Sessions
        </Link>
      </nav>
      <Outlet />
    </>
  );
}

export function Pending() {
  return <div className="skeleton tall" aria-busy="true" aria-label="Loading" />;
}

export function ErrorView({ error }: ErrorComponentProps) {
  return (
    <p className="alert" role="alert">
      {error instanceof Error ? error.message : String(error)}
    </p>
  );
}

export function NotFound() {
  useDocumentTitle("Page not found | Stile");
  return (
    <div className="empty">
      <p className="empty-title">Page not found</p>
      <p className="muted">Run `stile open` inside your repo to get a working link.</p>
    </div>
  );
}
