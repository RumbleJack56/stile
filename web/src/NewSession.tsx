import { useNavigate, useRouter } from "@tanstack/react-router";
import { FormEvent, useEffect, useId, useState } from "react";
import { createSession, Project } from "./api";
import { Page, PageHeading, useDocumentTitle } from "./Page";

type Outcome = { status: "idle" } | { status: "creating" } | { status: "failed"; message: string };

const examples = ["login rate limiting", "retry failed webhook deliveries", "paginate the audit log", "fix the flaky checkout test"];

function useRotatingExample(paused: boolean): [number, string] {
  const [index, setIndex] = useState(0);
  useEffect(() => {
    if (paused || matchMedia("(prefers-reduced-motion: reduce)").matches || document.documentElement.dataset.motion === "reduced") return;
    const timer = window.setInterval(() => setIndex((current) => (current + 1) % examples.length), 3200);
    return () => window.clearInterval(timer);
  }, [paused]);
  return [index, examples[index]];
}

export function NewSession({ project }: { project: Project }) {
  const router = useRouter();
  const navigate = useNavigate();
  const fieldId = useId();
  const [title, setTitle] = useState("");
  const [outcome, setOutcome] = useState<Outcome>({ status: "idle" });
  const creating = outcome.status === "creating";
  const [exampleIndex, example] = useRotatingExample(title !== "");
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
    <Page narrow>
      <section className="new">
        <PageHeading>Name this session</PageHeading>
        <p className="muted lead">A label to find it later. Stile gives the session its own branch and worktree, so your checkout stays untouched. You tell the agent what to do in its own terminal.</p>
        <form className="pill-form" onSubmit={submit}>
          <label className="sr-only" htmlFor={fieldId}>
            Session title
          </label>
          <div className="pill-field">
            <input id={fieldId} type="text" value={title} onChange={(event) => setTitle(event.target.value)} autoFocus autoComplete="off" disabled={creating} />
            {title === "" && (
              <span className="pill-example" aria-hidden="true" key={exampleIndex}>
                {example}
              </span>
            )}
          </div>
          <button type="submit" className="pill-button" disabled={creating || title.trim() === ""}>
            {creating && <span className="spinner" aria-hidden="true" />}
            <span>{creating ? "Creating" : "Create session"}</span>
          </button>
        </form>
        <p className="muted hint">It starts from the last commit of your main checkout. Uncommitted changes are not included.</p>
        {outcome.status === "failed" && (
          <p className="alert" role="alert">
            {outcome.message}
          </p>
        )}
      </section>
    </Page>
  );
}
