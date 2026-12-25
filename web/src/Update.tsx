import { useRouter } from "@tanstack/react-router";
import { useEffect, useId, useState } from "react";
import { useSessionActivity } from "./Activity";
import { toast } from "./Announcer";
import { bringUpToDate, SessionDetail, SessionOverview } from "./api";
import { copyToClipboard } from "./CopyButton";
import { plural } from "./diffLines";
import { Icon } from "./Icons";
import { focusOverview } from "./Page";

const request = "Your branch was updated. Run stile status and do what it says.";

export function Update({ session, overview, projectId }: { session: SessionDetail; overview: SessionOverview; projectId: string }) {
  const router = useRouter();
  const reasonId = useId();
  const { kind } = useSessionActivity(projectId, session);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<Error>();
  const { behind, tested, kept = [] } = overview;
  const untested = session.sync?.state === "untested" ? session.sync : undefined;
  const clashes = session.sync?.state === "needed";
  useEffect(() => setFailure(undefined), [behind?.head, behind?.tip]);
  const line = clashes ? undefined : behind;
  if (session.archived || (!line && !untested && !tested && !failure && kept.length === 0)) return null;

  async function run() {
    if (!behind) return;
    setBusy(true);
    setFailure(undefined);
    try {
      await bringUpToDate(projectId, session.id, { tip: behind.tip, branch: behind.branch, head: behind.head });
      await router.invalidate();
      toast(`Up to date with ${behind.branch}`);
      focusOverview();
    } catch (caught) {
      setFailure(caught as Error);
      await router.invalidate();
    }
    setBusy(false);
  }

  return (
    <div className="update">
      {line && (
        <div className="update-behind">
          <p>
            {line.branch} has {plural(line.commits, "new commit")}
            {line.conflicts && `. This session conflicts with ${line.commits === 1 ? "it" : "them"}`}
          </p>
          {!line.conflicts && (
            <button type="button" className="secondary small" onClick={(event) => event.detail < 2 && run()} disabled={busy || Boolean(line.blocker)} aria-describedby={line.blocker ? reasonId : undefined}>
              {busy ? "Updating…" : "Bring up to date"}
            </button>
          )}
          {!line.conflicts && line.blocker && (
            <p className="muted" id={reasonId}>
              {line.blocker}
            </p>
          )}
        </div>
      )}
      {untested &&
        (kind === "working" ? (
          <p>Updated onto {untested.branch}, not re-tested yet. The agent is at work.</p>
        ) : (
          <p>
            Updated onto {untested.branch}, not re-tested yet. Tell the agent in its terminal: “{request}”
            <button type="button" className="icon-button small" title="Copy" onClick={() => copyToClipboard(request, true)}>
              <Icon name="copy" size={15} />
              <span className="sr-only">Copy “{request}”</span>
            </button>
          </p>
        ))}
      {!untested && tested && overview.apply.commits > 0 && (
        <p className="muted update-tested">Re-tested after the update: {tested.summary}</p>
      )}
      {kept.map(({ ref, files, restore }) => (
        <div className="alert" role="alert" key={ref}>
          <p>
            An update was undone while files in the worktree were changing. {plural(files.length, "file")} kept: <code>{files.join(", ")}</code>. Bring {files.length === 1 ? "it" : "them"} back with:
          </p>
          <pre className="git-said">{restore}</pre>
          <button type="button" className="secondary small" onClick={() => copyToClipboard(restore, true)}>
            Copy the command
          </button>
        </div>
      ))}
      {failure && !kept.some(({ ref }) => failure.message.includes(ref)) && (
        <div className="alert" role="alert">
          <p>{failure.message}</p>
          {typeof failure.cause === "string" && (
            <details>
              <summary>What git said</summary>
              <pre className="git-said">{failure.cause}</pre>
            </details>
          )}
        </div>
      )}
    </div>
  );
}
