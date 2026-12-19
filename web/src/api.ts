export type Project = {
  id: string;
  name: string;
  path: string;
};

export type Session = {
  id: string;
  title: string;
  branch: string;
  base_commit: string;
  worktree: string;
  created_at?: string;
};

const unreachable = "Cannot reach the Stile daemon. Run `stile open` in the repo to start it.";

async function daemon(path: string, init?: RequestInit): Promise<Response> {
  try {
    return await fetch(path, init);
  } catch {
    throw new Error(unreachable);
  }
}

export async function fetchProject(id: string): Promise<Project> {
  const response = await daemon(`/api/projects/${encodeURIComponent(id)}`);
  if (response.status === 404) {
    throw new Error("This project is not registered with the daemon. Run `stile open` in the repo.");
  }
  if (!response.ok) {
    throw new Error(`The daemon answered ${response.status}.`);
  }
  return response.json();
}

export async function fetchSessions(projectId: string): Promise<Session[]> {
  const response = await daemon(`/api/projects/${encodeURIComponent(projectId)}/sessions`);
  if (!response.ok) {
    throw new Error(`The daemon answered ${response.status}. If it was restarted, run \`stile open\` again in the repo.`);
  }
  return response.json();
}

export async function createSession(projectId: string, title: string): Promise<Session> {
  const response = await daemon(`/api/projects/${encodeURIComponent(projectId)}/sessions`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ title }),
  });
  if (!response.ok) {
    throw new Error((await response.text()).trim() || `The daemon answered ${response.status}.`);
  }
  return response.json();
}
