import { useEffect, useState } from "react";
import { NewSession } from "./NewSession";

type Project = {
  id: string;
  name: string;
  path: string;
};

type Loaded =
  | { status: "loading" }
  | { status: "ready"; project: Project }
  | { status: "failed"; message: string };

function projectIdFromPath(pathname: string): string | null {
  const [, section, id] = pathname.split("/");
  return section === "p" && id ? decodeURIComponent(id) : null;
}

async function fetchProject(id: string): Promise<Project> {
  const response = await fetch(`/api/projects/${encodeURIComponent(id)}`);
  if (response.status === 404) {
    throw new Error("This project is not registered with the daemon. Run `stile open` in the repo.");
  }
  if (!response.ok) {
    throw new Error(`The daemon answered ${response.status}.`);
  }
  return response.json();
}

export function App() {
  const projectId = projectIdFromPath(window.location.pathname);
  const [loaded, setLoaded] = useState<Loaded>({ status: "loading" });

  useEffect(() => {
    if (!projectId) return;
    fetchProject(projectId).then(
      (project) => {
        document.title = `${project.name} - stile`;
        setLoaded({ status: "ready", project });
      },
      (error: Error) => setLoaded({ status: "failed", message: error.message }),
    );
  }, [projectId]);

  if (!projectId) {
    return (
      <main>
        <h1>Stile</h1>
        <p className="muted">Run `stile open` inside a git repo to open its project.</p>
      </main>
    );
  }
  if (loaded.status === "loading") {
    return (
      <main>
        <p className="muted">Loading project...</p>
      </main>
    );
  }
  if (loaded.status === "failed") {
    return (
      <main>
        <h1>Stile</h1>
        <p>{loaded.message}</p>
      </main>
    );
  }
  return (
    <main>
      <h1>{loaded.project.name}</h1>
      <p className="muted">{loaded.project.path}</p>
      <p className="muted">project id: {loaded.project.id}</p>
      <NewSession projectId={loaded.project.id} />
    </main>
  );
}
