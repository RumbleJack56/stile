import { ErrorComponentProps, Link, Outlet, useLocation, useNavigate } from "@tanstack/react-router";
import { Project } from "./api";
import { Announcer } from "./Announcer";
import logoUrl from "./assets/logo.webp";
import markUrl from "./assets/mark.webp";
import { Keyboard } from "./Keyboard";
import { useShortcuts } from "./keys";
import { useDocumentTitle } from "./Page";

function skipToMain(event: React.MouseEvent) {
  event.preventDefault();
  document.getElementById("main")?.focus();
}

export function Shell() {
  const atHome = useLocation({ select: (location) => location.pathname === "/" });
  return (
    <>
      <a className="skip" href="#main" onClick={skipToMain}>
        Skip to content
      </a>
      <Announcer />
      <main id="main" tabIndex={-1}>
        {!atHome && (
          <p className="brand">
            <img src={markUrl} alt="" width="28" height="30" />
            <span>stile</span>
          </p>
        )}
        <Outlet />
      </main>
      <Keyboard />
    </>
  );
}

export function Home() {
  useDocumentTitle("Stile");
  return (
    <div className="hero">
      <img src={logoUrl} alt="Stile" width="200" height="225" />
      <h1>Open a project</h1>
      <p className="muted">
        Run <code>stile open</code> inside a git repo to open its project.
      </p>
    </div>
  );
}

export function ProjectLayout({ project }: { project: Project }) {
  const inSession = useLocation({ select: (location) => location.pathname.startsWith(`/p/${project.id}/s/`) });
  const navigate = useNavigate();
  useShortcuts([
    {
      id: "sessions",
      group: "Sessions",
      label: "Go to the sessions page",
      keys: ["g s"],
      run: () => navigate({ to: "/p/$projectId/sessions", params: { projectId: project.id } }),
    },
  ]);

  return (
    <>
      <header>
        <h1>{project.name}</h1>
        <p className="muted meta" title={`project id ${project.id}`}>
          {project.path}
        </p>
      </header>
      <nav className="tabs" aria-label="Project">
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
  useDocumentTitle("Something went wrong | Stile");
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
