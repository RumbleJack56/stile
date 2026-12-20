import { Link, useNavigate } from "@tanstack/react-router";
import { useRouter } from "@tanstack/react-router";
import { useMemo, useRef, useState } from "react";
import { ApplyStatus, Comment, OverviewCommit, OverviewHunk, SessionDetail, SessionOverview, UNCOMMITTED, applySession, setAccepted } from "./api";
import { Time } from "./Time";
import { toast } from "./Announcer";
import { CopyButton } from "./CopyButton";
import { isOpen, placeComments } from "./Comments";
import { capitalize, fileName, plural, rangeLabel } from "./diffLines";
import { Fraction } from "./Fraction";
import { Icon } from "./Icons";
import { useShortcuts } from "./keys";
import { KeyHint } from "./KeyHint";
import { usePaletteItems } from "./palette";
import { Prose } from "./Prose";
import { firstSubtask } from "./subtasks";

const commitContext = "commit:";

function fileCount(hunks: OverviewHunk[]): number {
  return new Set(hunks.map((hunk) => hunk.file)).size;
}

function Size({ added, removed }: { added: number; removed: number }) {
  return (
    <span className="size num">
      <span className="add-text">+{added}</span> <span className="remove-text">−{removed}</span>
    </span>
  );
}

type Status = { text: string; tone: "done" | "warn" | "plain" };

function statusOf(commit: OverviewCommit, session: SessionDetail): Status[] {
  const statuses: Status[] = [];
  const explained = commit.hunks.filter((hunk) => hunk.why).length;
  if (commit.hunks.length > 0) {
    if (explained === commit.hunks.length) statuses.push({ text: "every hunk explained", tone: "done" });
    else if (explained === 0) statuses.push({ text: "no hunk explained", tone: "warn" });
    else statuses.push({ text: `${plural(commit.hunks.length - explained, "hunk")} without a why`, tone: "warn" });
    const accepted = commit.hunks.filter((hunk) => hunk.accepted).length;
    statuses.push(accepted === commit.hunks.length ? { text: "every hunk accepted", tone: "done" } : { text: `${accepted} of ${commit.hunks.length} accepted`, tone: "plain" });
  }
  const onThis = (comment: Comment) => comment.context === commitContext + commit.id;
  const drafted = session.draft.comments.filter(onThis).length;
  if (drafted > 0) statuses.push({ text: `${plural(drafted, "draft comment")}, not sent`, tone: "plain" });
  for (const review of session.reviews) {
    const count = review.comments.filter(onThis).length;
    if (count === 0) continue;
    const answered = review.comments.filter((comment) => onThis(comment) && comment.reply).length;
    statuses.push(
      review.done
        ? { text: `review ${review.number} addressed`, tone: "done" }
        : { text: answered > 0 ? `review ${review.number}: ${answered} of ${count} answered` : `review ${review.number} waiting on the agent`, tone: "plain" },
    );
  }
  return statuses;
}

function ProcessMap({ hunks, projectId, sessionId, commitId }: { hunks: OverviewHunk[]; projectId: string; sessionId: string; commitId: string }) {
  return (
    <table className="process">
      <thead>
        <tr>
          <th scope="col" className="num">
            #
          </th>
          <th scope="col">Where</th>
          <th scope="col" className="num">
            Change
          </th>
          <th scope="col">What and why</th>
        </tr>
      </thead>
      <tbody>
        {hunks.map((hunk, index) => {
          return (
            <tr key={hunk.id}>
              <td className="num muted">
                {hunk.accepted ? (
                  <span className="status-done" title="Accepted">
                    <Icon name="check" size={13} />
                    <span className="sr-only">{index + 1}, accepted</span>
                  </span>
                ) : (
                  index + 1
                )}
              </td>
              <td className="process-where">
                <Link to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId }} search={{ commit: commitId, hunk: index + 1 }} className="process-link" title={`Open ${hunk.file}, ${rangeLabel(hunk)}`}>
                  <code>{fileName(hunk.file)}</code>
                  <span className="muted">{capitalize(rangeLabel(hunk))}</span>
                </Link>
              </td>
              <td className="num">
                <Size added={hunk.added} removed={hunk.removed} />
              </td>
              <td className={hunk.why ? "process-why" : "process-why missing"}>{hunk.why || "No reason given"}</td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

// Accepts hunks, then puts focus on a stable element: the button that was pressed disappears once nothing is left to accept.
function useAcceptHunks(projectId: string, sessionId: string) {
  const router = useRouter();
  return async (ids: string[], done: string, focusAfter: () => HTMLElement | null) => {
    try {
      await setAccepted(projectId, sessionId, ids, true);
      await router.invalidate();
      toast(done);
      requestAnimationFrame(() => focusAfter()?.focus());
    } catch (failure) {
      toast(failure instanceof Error ? failure.message : String(failure));
    }
  };
}

function SubtaskCard({ commit, number, total, session, projectId, held }: { commit: OverviewCommit; number: number; total: number; session: SessionDetail; projectId: string; held: Set<string> }) {
  const statuses = statusOf(commit, session);
  const accept = useAcceptHunks(projectId, session.id);
  const card = useRef<HTMLLIElement>(null);
  const unaccepted = commit.hunks.filter((hunk) => !hunk.accepted && !held.has(hunk.id)).map((hunk) => hunk.id);
  const heldHere = commit.hunks.filter((hunk) => !hunk.accepted && held.has(hunk.id)).length;

  return (
    <li className="subtask-card" ref={card}>
      <div className="subtask-card-head">
        <Fraction value={number} total={total} spoken={`Subtask ${number} of ${total}:`} />
        <h3>
          <Link to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId: session.id }} search={{ commit: commit.id }} title={commit.id.slice(0, 7)}>
            {commit.subject}
          </Link>
        </h3>
        <span className="subtask-figures num">
          <Size added={commit.added} removed={commit.removed} />
          <span className="muted">
            {plural(commit.hunks.length, "hunk")} · {plural(fileCount(commit.hunks), "file")}
          </span>
        </span>
      </div>
      {commit.body ? <Prose text={commit.body} className="subtask-card-goal" /> : <p className="subtask-card-goal muted">No description.</p>}
      {statuses.length > 0 && (
        <p className="subtask-status">
          {statuses.map((status) => (
            <span key={status.text} className={`status-${status.tone}`}>
              {status.tone === "done" && <Icon name="check" size={13} />}
              {status.text}
            </span>
          ))}
          {commit.large && <span className="status-warn">large commit</span>}
          {unaccepted.length > 0 && (
            <button
              type="button"
              className="text-button"
              onClick={() => accept(unaccepted, `Accepted ${plural(unaccepted.length, "hunk")} of subtask ${number}${heldHere > 0 ? `; ${plural(heldHere, "hunk")} with open comments left as they were` : ""}`, () => card.current?.querySelector("h3 a") ?? null)}
            >
              Accept all {plural(unaccepted.length, "hunk")}
            </button>
          )}
        </p>
      )}
      {commit.hunks.length > 0 && <ProcessMap hunks={commit.hunks} projectId={projectId} sessionId={session.id} commitId={commit.id} />}
      {commit.unshown > 0 && <p className="muted subtask-unshown">{plural(commit.unshown, "file")} not shown as hunks (binary, renamed or too large).</p>}
    </li>
  );
}

function ApplyError({ message }: { message: string }) {
  const marker = "git said:";
  const cut = message.indexOf(marker);
  if (cut === -1) {
    return (
      <p className="alert" role="alert">
        {message}
      </p>
    );
  }
  return (
    <div className="alert" role="alert">
      <p>{message.slice(0, cut).trim()}</p>
      <details>
        <summary>What git said</summary>
        <pre className="git-said">{message.slice(cut + marker.length).trim()}</pre>
      </details>
    </div>
  );
}

// The last step of a session: copy its commits onto the human's branch, once nothing blocks it.
function ApplySection({ apply, projectId, sessionId }: { apply: ApplyStatus; projectId: string; sessionId: string }) {
  const router = useRouter();
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const target = apply.branch || "your branch";

  async function run() {
    setBusy(true);
    setError("");
    try {
      await applySession(projectId, sessionId);
      await router.invalidate();
      toast(`Applied to ${target}`);
      setConfirming(false);
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : String(failure));
    }
    setBusy(false);
  }

  if (apply.applied) {
    return (
      <section className="apply done" aria-labelledby="apply-title">
        <h3 id="apply-title" className="status-done">
          <Icon name="check" size={16} /> Applied to <code>{apply.applied.branch}</code>
        </h3>
        <p className="muted num">
          {plural(apply.applied.commits.length, "commit")} copied onto {apply.applied.branch} <Time iso={apply.applied.at} />. The session's branch and worktree are unchanged.
        </p>
      </section>
    );
  }

  return (
    <section className="apply" aria-labelledby="apply-title">
      <h3 id="apply-title">
        Apply to <code>{target}</code>
      </h3>
      <p className="muted">
        Copies {plural(apply.commits, "commit")} onto {target} in your checkout, oldest first, with <code>git cherry-pick -x</code>.
        {apply.moved && ` ${target} has new commits since this session started; these go on top.`}
      </p>
      {apply.blockers.length > 0 && (
        <ul className="apply-blockers" aria-label="What has to happen first">
          {apply.blockers.map((blocker) => (
            <li key={blocker}>{blocker}</li>
          ))}
        </ul>
      )}
      {error && <ApplyError message={error} />}
      {apply.ready && !confirming && (
        <p className="apply-actions">
          <button type="button" onClick={() => setConfirming(true)}>
            Apply to {target}
          </button>
        </p>
      )}
      {apply.ready && confirming && (
        <p className="apply-actions">
          <span>
            Copy {plural(apply.commits, "commit")} onto {target}?
          </span>
          <button type="button" onClick={run} disabled={busy} autoFocus>
            {busy ? "Applying…" : "Apply"}
          </button>
          <button type="button" className="secondary" onClick={() => setConfirming(false)} disabled={busy}>
            Cancel
          </button>
        </p>
      )}
    </section>
  );
}

// The whole session as Markdown: the objective, then each subtask with its description and its hunks in the agent's order.
export function processMarkdown(session: SessionDetail, overview: SessionOverview): string {
  const oldestFirst = [...overview.commits].reverse();
  const lines = [`# ${session.title}`, ""];
  if (session.brief) lines.push(session.brief, "");
  oldestFirst.forEach((commit, index) => {
    lines.push(`## ${index + 1}/${oldestFirst.length} ${commit.subject}`, "", `${commit.id.slice(0, 7)} · +${commit.added} −${commit.removed} · ${plural(commit.hunks.length, "hunk")} in ${plural(fileCount(commit.hunks), "file")}`, "");
    if (commit.body) lines.push(commit.body.trim(), "");
    commit.hunks.forEach((hunk, step) => {
      lines.push(`${step + 1}. \`${hunk.file}\` ${rangeLabel(hunk)} (+${hunk.added} −${hunk.removed}): ${hunk.why || "no reason given"}`);
    });
    if (commit.hunks.length > 0) lines.push("");
  });
  return lines.join("\n").trimEnd() + "\n";
}

export function Overview({ session, overview, projectId }: { session: SessionDetail; overview: SessionOverview; projectId: string }) {
  const navigate = useNavigate();
  const accept = useAcceptHunks(projectId, session.id);
  const start = firstSubtask(session);
  const oldestFirst = [...overview.commits].reverse();
  const hunks = overview.commits.flatMap((commit) => commit.hunks);
  const files = new Set(hunks.map((hunk) => hunk.file)).size;
  const added = overview.commits.reduce((sum, commit) => sum + commit.added, 0);
  const removed = overview.commits.reduce((sum, commit) => sum + commit.removed, 0);
  const explained = hunks.filter((hunk) => hunk.why).length;
  const acceptedCount = hunks.filter((hunk) => hunk.accepted).length;

  const { held, acceptable } = useMemo(() => {
    const placed = placeComments(session.draft, session.reviews);
    const held = new Set<string>();
    const acceptable: string[] = [];
    for (const hunk of overview.commits.flatMap((commit) => commit.hunks)) {
      if (hunk.accepted) continue;
      if ((placed.get(hunk.id) ?? []).some(isOpen)) held.add(hunk.id);
      else acceptable.push(hunk.id);
    }
    return { held, acceptable };
  }, [session.draft, session.reviews, overview]);

  function acceptEverything() {
    const note = held.size > 0 ? `; ${plural(held.size, "hunk")} with open comments left as they were` : "";
    accept(acceptable, `Accepted ${plural(acceptable.length, "hunk")}${note}`, () => document.getElementById("overview-title"));
  }

  function startReview() {
    if (start) navigate({ to: "/p/$projectId/s/$sessionId", params: { projectId, sessionId: session.id }, search: { commit: start } });
  }

  useShortcuts(start ? [{ id: "start-review", run: startReview }] : []);
  usePaletteItems(start ? [{ id: "act-start-review", group: "Actions", label: "Start the review", keys: "Enter", icon: "steps", run: startReview }] : []);

  return (
    <section className="overview" aria-labelledby="overview-title">
      <h2 id="overview-title" className="sr-only" tabIndex={-1}>
        Overview
      </h2>
      <div className="overview-bar">
        {start && (
          <button type="button" className={overview.apply.ready ? "secondary start-review" : "start-review"} onClick={startReview}>
            Start review <KeyHint action="start-review" />
          </button>
        )}
        {overview.commits.length > 0 && (
          <dl className="overview-figures num">
            <div>
              <dt>Subtasks</dt>
              <dd>{overview.commits.length}</dd>
            </div>
            <div>
              <dt>Hunks</dt>
              <dd>
                {hunks.length} <span className="muted">in {plural(files, "file")}</span>
              </dd>
            </div>
            <div>
              <dt>Diff</dt>
              <dd>
                <Size added={added} removed={removed} />
              </dd>
            </div>
            <div>
              <dt>Explained</dt>
              <dd>
                {explained}/{hunks.length}
              </dd>
            </div>
            <div>
              <dt>Accepted</dt>
              <dd>
                {acceptedCount}/{hunks.length}
              </dd>
            </div>
          </dl>
        )}
        {acceptable.length > 0 && (
          <button type="button" className="text-button" onClick={acceptEverything}>
            Accept all {plural(acceptable.length, "hunk")}
          </button>
        )}
        {overview.commits.length > 0 && <CopyButton text={processMarkdown(session, overview)} label="Copy as Markdown" />}
      </div>

      {oldestFirst.length > 0 && (
        <ol className="subtasks" aria-label="Subtasks, in the order the agent did them">
          {oldestFirst.map((commit, index) => (
            <SubtaskCard key={commit.id} commit={commit} number={index + 1} total={oldestFirst.length} session={session} projectId={projectId} held={held} />
          ))}
        </ol>
      )}

      {session.uncommitted.files > 0 && (
        <p className="overview-uncommitted">
          <Link to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId: session.id }} search={{ commit: UNCOMMITTED }}>
            Uncommitted changes
          </Link>{" "}
          <span className="muted num">
            {plural(session.uncommitted.files, "file")} · <Size added={session.uncommitted.added} removed={session.uncommitted.removed} />, not committed yet
          </span>
        </p>
      )}

      {oldestFirst.length > 0 && <ApplySection apply={overview.apply} projectId={projectId} sessionId={session.id} />}

      {oldestFirst.length === 0 && session.uncommitted.files === 0 && (
        <div className="empty">
          <p className="empty-title">No commits yet</p>
          <p className="muted">The agent's commits show up here as subtasks while it works.</p>
        </div>
      )}
    </section>
  );
}
