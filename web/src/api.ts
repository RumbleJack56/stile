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

export type Commit = {
  id: string;
  subject: string;
  body: string;
};

export type DiffLine = {
  kind: "context" | "add" | "remove";
  old?: number;
  new?: number;
  text: string;
};

export type Hunk = {
  id: string;
  why: string;
  alt_rejected: string;
  order: number;
  file: string;
  old_start: number;
  old_count: number;
  new_start: number;
  new_count: number;
  added: number;
  removed: number;
  size: number;
  oversized: boolean;
  lines: DiffLine[];
};

export type Unshown = {
  file: string;
  reason: string;
};

export type CommitSummary = {
  id: string;
  subject: string;
  merge: boolean;
  added: number;
  removed: number;
  large: boolean;
};

export type Uncommitted = {
  files: number;
  added: number;
  removed: number;
  large: boolean;
  error?: string;
};

export type SessionDetail = Session & {
  commits_ahead: number;
  commits: CommitSummary[];
  uncommitted: Uncommitted;
  selected: string;
  commit: Commit | null;
  hunks: Hunk[];
  unshown: Unshown[];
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

export async function fetchSession(projectId: string, sessionId: string, commit?: string): Promise<SessionDetail | null> {
  const query = commit ? `?commit=${encodeURIComponent(commit)}` : "";
  const response = await daemon(`/api/projects/${encodeURIComponent(projectId)}/sessions/${encodeURIComponent(sessionId)}${query}`);
  if (response.status === 404 && !commit) {
    return null;
  }
  if (response.status === 404) {
    throw new Error((await response.text()).trim());
  }
  if (!response.ok) {
    throw new Error((await response.text()).trim() || `The daemon answered ${response.status}.`);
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
