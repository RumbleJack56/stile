export type Project = {
  id: string;
  name: string;
  path: string;
};

export type ProjectSummary = Project & {
  working: number;
  last_active: string;
  missing: boolean;
  recent: Session[];
};

export type Agent = {
  pid: number;
  started: string;
  chat?: string;
  since: string;
  note?: string;
};

export type Activity = {
  state: "idle" | "working" | "stopped";
  note?: string;
  since?: string;
  last_seen?: string;
  agents?: Agent[];
};

export type Sync = {
  state: "needed" | "untested" | "syncing";
  branch: string;
  files?: string[];
  commit?: string;
  stuck?: boolean;
  busy?: boolean;
};

export type Session = {
  id: string;
  title: string;
  branch: string;
  base_commit: string;
  worktree: string;
  created_at?: string;
  last_active?: string;
  brief?: string;
  archived?: { at: string; tip: string };
  activity: Activity;
  sync?: Sync;
  damaged?: string;
  repair?: string;
  remove?: string;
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
  heading: string;
  old_start: number;
  old_count: number;
  new_start: number;
  new_count: number;
  added: number;
  removed: number;
  size: number;
  oversized: boolean;
  accepted: boolean;
  changed_by_update?: boolean;
  lines: DiffLine[];
};

export type FileChange = {
  id: string;
  file: string;
  reason: string;
  accepted: boolean;
  changed_by_update?: boolean;
};

export type CommitSummary = {
  id: string;
  subject: string;
  merge: boolean;
  added: number;
  removed: number;
  large: boolean;
  left?: number;
  applied?: boolean;
};

export type Uncommitted = {
  files: number;
  added: number;
  removed: number;
  large: boolean;
  error?: string;
  left_out?: string[];
  left_out_count?: number;
};

export type Side = "" | "new" | "old";

export const UNCOMMITTED = "uncommitted";

export type Comment = {
  id: string;
  context: string;
  file: string;
  hunk: string;
  line: number;
  side: Side;
  quote: string;
  text: string;
  created_at: string;
  reply?: { status: "addressed" | "wont_do"; text: string; commit?: string; at: string };
};

export type Draft = {
  overall: string;
  comments: Comment[];
};

export type ReviewRound = {
  number: number;
  submitted_at: string;
  tip: string;
  stage: string;
  overall: string;
  comments: Comment[];
  done: { at: string; summary: string } | null;
};

export type NewComment = {
  commit: string;
  hunk: string;
  line: number;
  side: Side;
  text: string;
};

export type SessionDetail = Session & {
  asked: number;
  commits_ahead: number;
  commits: CommitSummary[];
  uncommitted: Uncommitted;
  selected: string;
  commit: Commit | null;
  hunks: Hunk[];
  file_changes: FileChange[];
  draft: Draft;
  reviews: ReviewRound[];
};

export type OverviewHunk = Pick<Hunk, "id" | "file" | "old_start" | "old_count" | "new_start" | "new_count" | "added" | "removed" | "oversized" | "why" | "order" | "accepted" | "changed_by_update">;

export type Reviewable = OverviewHunk | FileChange;

export type OverviewCommit = CommitSummary & {
  body: string;
  hunks: OverviewHunk[];
  file_changes: FileChange[];
};

export type Applied = {
  at: string;
  branch: string;
  from: string;
  commits: string[];
};

export type ApplyStrategy = "squash" | "replay";

export type ApplyStatus = {
  branch: string;
  tip: string;
  head: string;
  moved: boolean;
  commits: number;
  ready: boolean;
  blockers: string[];
  applied?: Applied[];
  lacks?: string;
  prediction?: Record<ApplyStrategy, ApplyPrediction>;
};

export type ApplyPrediction = {
  commits: number;
  skipped: number;
  conflicted: boolean;
  stopped_at?: Commit;
  conflicts: ApplyConflict[];
};

export type ApplyConflict = {
  file: string;
  session: Commit[];
  branch: Commit[];
};

type ApplyFailure = {
  error: string;
  git_output?: string;
};

export type Sibling = {
  id: string;
  title: string;
  files: string[];
  conflicts: string[];
  uncommitted: string[];
};

export type Behind = {
  branch: string;
  head: string;
  tip: string;
  commits: number;
  blocker?: string;
  conflicts?: string[];
};

export type SessionOverview = {
  commits: OverviewCommit[];
  apply: ApplyStatus;
  siblings: Sibling[];
  behind?: Behind;
  tested?: { summary: string; at: string };
  kept?: { ref: string; files: string[]; restore: string; cancelled?: boolean }[];
  dropped?: { subject: string; had?: boolean }[];
  sync?: Sync;
  ignored?: string[];
  ignored_count?: number;
};

const unregistered = "This project is not registered with the daemon. Run `stile open` in the repo.";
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
    throw new Error(unregistered);
  }
  if (!response.ok) {
    throw new Error(`The daemon answered ${response.status}.`);
  }
  return response.json();
}

export async function fetchProjects(): Promise<ProjectSummary[]> {
  const response = await daemon("/api/projects");
  if (!response.ok) {
    throw new Error(`The daemon answered ${response.status}.`);
  }
  return response.json();
}

export async function fetchSessions(projectId: string): Promise<Session[]> {
  const response = await daemon(`/api/projects/${encodeURIComponent(projectId)}/sessions`);
  if (response.status === 404) {
    throw new Error(unregistered);
  }
  if (!response.ok) {
    throw new Error(`The daemon answered ${response.status}. If it was restarted, run \`stile open\` again in the repo.`);
  }
  return response.json();
}

export async function fetchOverview(projectId: string, sessionId: string): Promise<SessionOverview | null> {
  const response = await daemon(`/api/projects/${encodeURIComponent(projectId)}/sessions/${encodeURIComponent(sessionId)}/overview`);
  if (response.status === 404 || response.status === 409) {
    return null;
  }
  if (!response.ok) {
    throw new Error((await response.text()).trim() || `The daemon answered ${response.status}.`);
  }
  return response.json();
}

export async function fetchSession(projectId: string, sessionId: string, commit?: string): Promise<SessionDetail | null> {
  const asked = performance.now();
  const query = commit ? `?commit=${encodeURIComponent(commit)}` : "";
  const response = await daemon(`/api/projects/${encodeURIComponent(projectId)}/sessions/${encodeURIComponent(sessionId)}${query}`);
  if (response.status === 404 && !commit) {
    return null;
  }
  if (!response.ok) {
    throw new Error((await response.text()).trim() || `The daemon answered ${response.status}.`);
  }
  return { ...(await response.json()), asked };
}

export async function createSession(projectId: string, title: string): Promise<Omit<Session, "activity">> {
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

function sessionPath(projectId: string, sessionId: string): string {
  return `/api/projects/${encodeURIComponent(projectId)}/sessions/${encodeURIComponent(sessionId)}`;
}

async function write(path: string, method: string, body?: unknown): Promise<void> {
  const response = await daemon(path, { method, headers: { "Content-Type": "application/json" }, body: body === undefined ? undefined : JSON.stringify(body) });
  if (!response.ok) {
    if (response.headers.get("Content-Type") === "application/json") {
      const failure: ApplyFailure = await response.json();
      throw new Error(failure.error, { cause: failure.git_output });
    }
    throw new Error((await response.text()).trim() || `The daemon answered ${response.status}.`);
  }
}

export function addComment(projectId: string, sessionId: string, comment: NewComment): Promise<void> {
  return write(`${sessionPath(projectId, sessionId)}/comments`, "POST", comment);
}

export function editComment(projectId: string, sessionId: string, commentId: string, text: string): Promise<void> {
  return write(`${sessionPath(projectId, sessionId)}/comments/${encodeURIComponent(commentId)}`, "PATCH", { text });
}

export function deleteComment(projectId: string, sessionId: string, commentId: string): Promise<void> {
  return write(`${sessionPath(projectId, sessionId)}/comments/${encodeURIComponent(commentId)}`, "DELETE");
}

export function saveOverall(projectId: string, sessionId: string, text: string): Promise<void> {
  return write(`${sessionPath(projectId, sessionId)}/review/overall`, "PUT", { text });
}

export async function submitReview(projectId: string, sessionId: string, overall: string): Promise<void> {
  await saveOverall(projectId, sessionId, overall);
  await write(`${sessionPath(projectId, sessionId)}/reviews`, "POST", {});
}

export function saveBrief(projectId: string, sessionId: string, brief: string): Promise<void> {
  return write(`${sessionPath(projectId, sessionId)}/brief`, "POST", { brief });
}

export function setAccepted(projectId: string, sessionId: string, changes: Record<string, string[]>, accepted: boolean): Promise<void> {
  return write(`${sessionPath(projectId, sessionId)}/accepted`, "PUT", { accepted, changes });
}

export function repairSession(projectId: string, sessionId: string): Promise<void> {
  return write(`${sessionPath(projectId, sessionId)}/repair`, "POST", {});
}

export function removeSession(projectId: string, sessionId: string): Promise<void> {
  return write(`${sessionPath(projectId, sessionId)}/remove`, "POST", {});
}

export function applySession(projectId: string, sessionId: string, seen: { strategy: ApplyStrategy; tip: string; branch: string; head: string }): Promise<void> {
  return write(`${sessionPath(projectId, sessionId)}/apply`, "POST", seen);
}

export function bringUpToDate(projectId: string, sessionId: string, seen: { tip: string; branch: string; head: string }): Promise<void> {
  return write(`${sessionPath(projectId, sessionId)}/sync`, "POST", seen);
}

export function cancelUpdate(projectId: string, sessionId: string, tip: string): Promise<void> {
  return write(`${sessionPath(projectId, sessionId)}/sync/cancel`, "POST", { tip });
}

export function archiveSession(projectId: string, sessionId: string, tip: string): Promise<void> {
  return write(`${sessionPath(projectId, sessionId)}/archive`, "POST", { tip });
}
