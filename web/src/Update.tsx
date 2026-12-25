import { useEffect, useState } from "react";
import { useSessionActivity } from "./Activity";
import { SessionDetail, SessionOverview } from "./api";
import { BringUp } from "./BringUp";
import { copyToClipboard } from "./CopyButton";
import { plural } from "./diffLines";
import { Icon } from "./Icons";

const request = "Your branch was updated. Run stile status and do what it says.";

export function Update({ session, overview, projectId }: { session: SessionDetail; overview: SessionOverview; projectId: string }) {
  const { kind } = useSessionActivity(projectId, session);
  const [failure, setFailure] = useState<Error>();
  const { behind, tested, kept = [], dropped = [] } = overview;
  const untested = session.sync?.state === "untested" ? session.sync : undefined;
  const clashes = session.sync?.state === "needed";
  const waiting = session.sync?.state === "syncing";
  useEffect(() => setFailure(undefined), [behind?.head, behind?.tip]);
  const line = clashes ? undefined : behind;
  if (session.archived || (!line && !untested && !tested && !failure && kept.length === 0 && dropped.length === 0)) return null;

  return (
    <div className="update">
      {line && (
        <div className="update-behind">
          <p>
            {line.branch} has {plural(line.commits, "new commit")}
            {line.conflicts && `. This session conflicts with ${line.commits === 1 ? "it" : "them"}`}
          </p>
          <BringUp projectId={projectId} sessionId={session.id} behind={line} onFailure={setFailure} />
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
      {dropped.map(({ subject, had }, at) =>
        had ? (
          <p className="muted" key={at}>
            Already on your branch, so not repeated: “{subject}”.
          </p>
        ) : (
          <p className="status-warn" key={at}>
            Left out by the update, nothing of it was left to commit: “{subject}”.
          </p>
        ),
      )}
      {!untested && !waiting && tested && overview.apply.commits > 0 && (
        <p className="muted update-tested">Re-tested after the update: {tested.summary}</p>
      )}
      {kept.map(({ ref, files, restore, cancelled }) => (
        <div className="alert" role="alert" key={ref}>
          <p>
            {cancelled ? "The update was cancelled" : "An update was undone while files in the worktree were changing"}. {plural(files.length, "file")} kept: <code>{files.join(", ")}</code>. Bring {files.length === 1 ? "it" : "them"} back with:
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
