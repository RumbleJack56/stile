import { useNavigate, useRouter } from "@tanstack/react-router";
import { FormEvent, useState } from "react";
import { createSession, Project } from "./api";
import { useDocumentTitle } from "./Page";

type Outcome = { status: "idle" } | { status: "creating" } | { status: "failed"; message: string };

export function NewSession({ project }: { project: Project }) {
  const router = useRouter();
  const navigate = useNavigate();
  const [title, setTitle] = useState("");
  const [outcome, setOutcome] = useState<Outcome>({ status: "idle" });
  const creating = outcome.status === "creating";
  useDocumentTitle(`New session | ${project.name} - Stile`);

  async function submit(event: FormEvent) {
    event.preventDefault();
    setOutcome({ status: "creating" });
    try {
      const session = await createSession(project.id, title);
      await router.invalidate();
      await navigate({ to: "/p/$projectId/s/$sessionId", params: { projectId: project.id, sessionId: session.id } });
    } catch (error) {
      setOutcome({ status: "failed", message: error instanceof Error ? error.message : String(error) });
    }
  }

  return (
    <section>
      <h2>New session</h2>
      <p className="muted lead">
        A session is one task for your agent. Stile gives it its own branch and worktree, so your checkout stays
        untouched.
      </p>
      <form onSubmit={submit}>
        <input
          value={title}
          onChange={(event) => setTitle(event.target.value)}
          placeholder="What is the task? For example: login rate limiting"
          aria-label="Session title"
          autoFocus
          disabled={creating}
        />
        <button type="submit" disabled={creating || title.trim() === ""}>
          {creating ? "Creating..." : "Create"}
        </button>
      </form>
      <p className="muted hint">It starts from the last commit of your main checkout. Uncommitted changes are not included.</p>
      {outcome.status === "failed" && (
        <p className="alert" role="alert">
          {outcome.message}
        </p>
      )}
    </section>
  );
}
