import { FormEvent, useState } from "react";

type Session = {
  id: string;
  title: string;
  branch: string;
  base_commit: string;
  worktree: string;
};

type Outcome =
  | { status: "idle" }
  | { status: "creating" }
  | { status: "created"; session: Session }
  | { status: "failed"; message: string };

async function createSession(projectId: string, title: string): Promise<Session> {
  const response = await fetch(`/api/projects/${encodeURIComponent(projectId)}/sessions`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ title }),
  });
  if (!response.ok) {
    throw new Error((await response.text()).trim() || `The daemon answered ${response.status}.`);
  }
  return response.json();
}

export function NewSession({ projectId }: { projectId: string }) {
  const [title, setTitle] = useState("");
  const [outcome, setOutcome] = useState<Outcome>({ status: "idle" });

  function submit(event: FormEvent) {
    event.preventDefault();
    setOutcome({ status: "creating" });
    createSession(projectId, title).then(
      (session) => {
        setTitle("");
        setOutcome({ status: "created", session });
      },
      (error: Error) => setOutcome({ status: "failed", message: error.message }),
    );
  }

  return (
    <section>
      <h2>New session</h2>
      <form onSubmit={submit}>
        <input
          value={title}
          onChange={(event) => setTitle(event.target.value)}
          placeholder="Session title, for example: login rate limiting"
          aria-label="Session title"
          autoFocus
        />
        <button type="submit" disabled={outcome.status === "creating" || title.trim() === ""}>
          Create
        </button>
      </form>
      <p className="muted">
        The session starts from the last commit of your main checkout. Uncommitted changes are not included.
      </p>
      {outcome.status === "failed" && <p className="error">{outcome.message}</p>}
      {outcome.status === "created" && (
        <dl>
          <dt>Session</dt>
          <dd>{outcome.session.id}</dd>
          <dt>Branch</dt>
          <dd>{outcome.session.branch}</dd>
          <dt>Base commit</dt>
          <dd>{outcome.session.base_commit}</dd>
          <dt>Worktree</dt>
          <dd>{outcome.session.worktree}</dd>
        </dl>
      )}
    </section>
  );
}
