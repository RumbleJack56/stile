import { Link, useNavigate } from "@tanstack/react-router";
import { Comment, OverviewCommit, OverviewHunk, SessionDetail, SessionOverview, UNCOMMITTED } from "./api";
import { CopyButton } from "./CopyButton";
import { capitalize, plural, rangeLabel } from "./diffLines";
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
  }
  const onThis = (comment: Comment) => comment.context === commitContext + commit.id;
  const drafted = session.draft.comments.filter(onThis).length;
  if (drafted > 0) statuses.push({ text: `${plural(drafted, "draft comment")}, not sent`, tone: "plain" });
  for (const review of session.reviews) {
    const count = review.comments.filter(onThis).length;
    if (count === 0) continue;
    statuses.push(review.done ? { text: `review ${review.number} addressed`, tone: "done" } : { text: `review ${review.number} waiting on the agent`, tone: "plain" });
  }
  return statuses;
}

function ProcessMap({ hunks }: { hunks: OverviewHunk[] }) {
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
          const cut = hunk.file.lastIndexOf("/") + 1;
          return (
            <tr key={hunk.id}>
              <td className="num muted">{index + 1}</td>
              <td className="process-where">
                <code title={hunk.file}>{hunk.file.slice(cut)}</code>
                <span className="muted">{capitalize(rangeLabel(hunk))}</span>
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

function SubtaskCard({ commit, number, total, session, projectId }: { commit: OverviewCommit; number: number; total: number; session: SessionDetail; projectId: string }) {
  const statuses = statusOf(commit, session);
  return (
    <li className="subtask-card">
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
        </p>
      )}
      {commit.hunks.length > 0 && <ProcessMap hunks={commit.hunks} />}
      {commit.unshown > 0 && <p className="muted subtask-unshown">{plural(commit.unshown, "file")} not shown as hunks (binary, renamed or too large).</p>}
    </li>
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
  const start = firstSubtask(session);
  const oldestFirst = [...overview.commits].reverse();
  const hunks = overview.commits.flatMap((commit) => commit.hunks);
  const files = new Set(hunks.map((hunk) => hunk.file)).size;
  const added = overview.commits.reduce((sum, commit) => sum + commit.added, 0);
  const removed = overview.commits.reduce((sum, commit) => sum + commit.removed, 0);
  const explained = hunks.filter((hunk) => hunk.why).length;

  function startReview() {
    if (start) navigate({ to: "/p/$projectId/s/$sessionId", params: { projectId, sessionId: session.id }, search: { commit: start } });
  }

  useShortcuts(start ? [{ id: "start-review", run: startReview }] : []);
  usePaletteItems(start ? [{ id: "act-start-review", group: "Actions", label: "Start the review", keys: "Enter", icon: "steps", run: startReview }] : []);

  return (
    <section className="overview" aria-labelledby="overview-title">
      <h2 id="overview-title" className="sr-only">
        Overview
      </h2>
      <div className="overview-bar">
        {start && (
          <button type="button" className="start-review" onClick={startReview}>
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
          </dl>
        )}
        {overview.commits.length > 0 && <CopyButton text={processMarkdown(session, overview)} label="Copy as Markdown" />}
      </div>

      {oldestFirst.length > 0 && (
        <ol className="subtasks" aria-label="Subtasks, in the order the agent did them">
          {oldestFirst.map((commit, index) => (
            <SubtaskCard key={commit.id} commit={commit} number={index + 1} total={oldestFirst.length} session={session} projectId={projectId} />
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

      {oldestFirst.length === 0 && session.uncommitted.files === 0 && (
        <div className="empty">
          <p className="empty-title">No commits yet</p>
          <p className="muted">The agent's commits show up here as subtasks while it works.</p>
        </div>
      )}
    </section>
  );
}
