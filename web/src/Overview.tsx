import { Link } from "@tanstack/react-router";
import { useRef, useState } from "react";
import { changesOf, heldNote, toAccept, useAcceptChanges } from "./accept";
import { OverviewCommit, OverviewHunk, Reviewable, SessionDetail, SessionOverview, UNCOMMITTED } from "./api";
import { isOpen, Placed, placeComments } from "./Comments";
import { copyToClipboard } from "./CopyButton";
import { capitalize, fileName, plural, rangeLabel } from "./diffLines";
import { Fraction } from "./Fraction";
import { FilePath } from "./HunkView";
import { Icon } from "./Icons";
import { AcceptedMark, SizeCounts } from "./Commits";
import { NextStep } from "./NextStep";
import { usePaletteItems } from "./palette";
import { Prose } from "./Prose";
import { LatestRound } from "./Rounds";
import { Siblings } from "./Siblings";
import { Update } from "./Update";

function fileCount(changes: Reviewable[]): number {
  return new Set(changes.map((change) => change.file)).size;
}

type Status = { text: string; tone: "warn" | "plain" };

function statusOf(commit: OverviewCommit, comments: Placed[]): Status[] {
  const statuses: Status[] = [];
  const unexplained = commit.hunks.filter((hunk) => !hunk.why).length;
  if (unexplained > 0) {
    statuses.push({ text: unexplained === commit.hunks.length ? "The agent explained none of these hunks." : `${plural(unexplained, "hunk")} without a why`, tone: "warn" });
  }
  const changes = changesOf(commit);
  const accepted = changes.filter((change) => change.accepted).length;
  if (!commit.applied && accepted < changes.length) statuses.push({ text: `${accepted} of ${changes.length} accepted`, tone: "plain" });
  const changed = changes.filter((change) => change.changed_by_update).length;
  if (!commit.applied && changed > 0) statuses.push({ text: `${changed} changed by update`, tone: "warn" });
  const drafted = comments.filter(({ round }) => round === null).length;
  if (drafted > 0) statuses.push({ text: `${plural(drafted, "draft comment")}, not sent`, tone: "plain" });
  const unanswered = comments.filter((item) => item.round !== null && isOpen(item)).length;
  if (unanswered > 0) statuses.push({ text: plural(unanswered, "open comment"), tone: "plain" });
  if (commit.large) statuses.push({ text: "large commit", tone: "warn" });
  return statuses;
}

function ProcessMap({ hunks, projectId, sessionId, commitId }: { hunks: OverviewHunk[]; projectId: string; sessionId: string; commitId: string }) {
  const explained = hunks.some((hunk) => hunk.why);
  return (
    <ol className="process" aria-label="Hunks">
      {hunks.map((hunk, index) => (
        <li key={hunk.id}>
          <span className="process-number muted">{hunk.accepted ? <AcceptedMark /> : index + 1}</span>
          <Link to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId }} search={{ commit: commitId, hunk: index + 1 }} className="process-link" title={`Open ${hunk.file}, ${rangeLabel(hunk)}`}>
            <code>{fileName(hunk.file)}</code> <span className="muted">{capitalize(rangeLabel(hunk))}</span>
          </Link>
          <SizeCounts added={hunk.added} removed={hunk.removed} />
          {hunk.why ? <span className="process-why">{hunk.why}</span> : explained && <span className="status-warn">No reason given</span>}
        </li>
      ))}
    </ol>
  );
}

function SubtaskCard({ commit, number, total, session, projectId }: { commit: OverviewCommit; number: number; total: number; session: SessionDetail; projectId: string }) {
  const accept = useAcceptChanges(projectId, session.id);
  const card = useRef<HTMLLIElement>(null);
  const [opened, setOpened] = useState(false);
  const changes = changesOf(commit);
  const placed = placeComments(session, commit.id);
  const comments = changes.flatMap((change) => placed.get(change.id) ?? []);
  const complete = changes.length > 0 && changes.every((change) => change.accepted);
  const foldable = complete && !comments.some(isOpen);
  const folded = foldable && !opened;
  const statuses = statusOf(commit, comments);
  const { free, held } = toAccept(commit, session);

  function acceptRest() {
    setOpened(false);
    accept({ [commit.id]: free }, `Accepted ${plural(free.length, "change")} of subtask ${number}${heldNote(held)}`, () => card.current?.querySelector("h3 a") ?? null);
  }

  return (
    <li className={folded ? "subtask-card folded" : "subtask-card"} ref={card}>
      <div className="subtask-card-head">
        <Fraction value={number} total={total} spoken={`Subtask ${number} of ${total}:`} />
        {complete && !commit.applied && <AcceptedMark />}
        <h3>
          <Link to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId: session.id }} search={{ commit: commit.id }} title={commit.id.slice(0, 7)}>
            {commit.subject}
          </Link>
        </h3>
        <span className="subtask-figures">
          {commit.applied && <span className="muted">applied</span>}
          {folded && <span className="muted">{plural(changes.length, "change")}</span>}
          <SizeCounts added={commit.added} removed={commit.removed} />
          {foldable && (
            <button type="button" className="icon-button fold-toggle" aria-expanded={!folded} onClick={() => setOpened(folded)} title={folded ? "Show the changes" : "Fold"}>
              <Icon name="down" size={16} />
              <span className="sr-only">Changes of subtask {number}</span>
            </button>
          )}
        </span>
      </div>
      {!folded && (
        <>
          {commit.body && <Prose text={commit.body} className="subtask-card-goal" />}
          {statuses.length > 0 && (
            <p className="subtask-status">
              {statuses.map((status) => (
                <span key={status.text} className={`status-${status.tone}`}>
                  {status.text}
                </span>
              ))}
              {free.length > 0 && !commit.applied && !session.archived && (
                <button type="button" className="text-button" onClick={acceptRest}>
                  Accept all {plural(free.length, "change")}
                </button>
              )}
            </p>
          )}
          {commit.hunks.length > 0 && <ProcessMap hunks={commit.hunks} projectId={projectId} sessionId={session.id} commitId={commit.id} />}
          {commit.file_changes.length > 0 && (
            <ul className="subtask-files" aria-label="File changes">
              {commit.file_changes.map((change) => (
                <li key={change.id}>
                  <FilePath file={change.file} />
                  <span>{change.reason}</span>
                  <span className={change.accepted ? "status-done" : "muted"}>{change.accepted ? "accepted" : "not accepted"}</span>
                </li>
              ))}
            </ul>
          )}
        </>
      )}
    </li>
  );
}

export function processMarkdown(session: SessionDetail, overview: SessionOverview): string {
  const oldestFirst = [...overview.commits].reverse();
  const lines = [`# ${session.title}`, ""];
  if (session.brief) lines.push(session.brief, "");
  oldestFirst.forEach((commit, index) => {
    const changes = changesOf(commit);
    lines.push(`## ${index + 1}/${oldestFirst.length} ${commit.subject}`, "", `${commit.id.slice(0, 7)} · +${commit.added} −${commit.removed} · ${plural(changes.length, "change")} in ${plural(fileCount(changes), "file")}`, "");
    if (commit.body) lines.push(commit.body.trim(), "");
    commit.hunks.forEach((hunk, step) => {
      lines.push(`${step + 1}. \`${hunk.file}\` ${rangeLabel(hunk)} (+${hunk.added} −${hunk.removed}): ${hunk.why || "no reason given"}`);
    });
    commit.file_changes.forEach((change) => lines.push(`- \`${change.file}\`: ${change.reason}`));
    if (changes.length > 0) lines.push("");
  });
  return lines.join("\n").trimEnd() + "\n";
}

export function Overview({ session, overview, projectId }: { session: SessionDetail; overview: SessionOverview; projectId: string }) {
  const oldestFirst = [...overview.commits].reverse();
  const latestReview = session.reviews.at(-1);

  usePaletteItems(
    oldestFirst.length > 0 ? [{ id: "act-markdown", group: "Actions", label: "Copy as Markdown", icon: "copy", run: () => copyToClipboard(processMarkdown(session, overview), true) }] : [],
  );

  return (
    <section className="overview" aria-labelledby="overview-title">
      <h2 id="overview-title" className="sr-only" tabIndex={-1}>
        Overview
      </h2>
      <NextStep session={session} overview={overview} projectId={projectId} />
      <Update session={session} overview={overview} projectId={projectId} />
      {latestReview && (latestReview.overall || latestReview.done) && <LatestRound review={latestReview} />}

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
            {plural(session.uncommitted.files, "file")}, not committed yet <SizeCounts added={session.uncommitted.added} removed={session.uncommitted.removed} />
          </span>
        </p>
      )}

      {oldestFirst.length === 0 && session.uncommitted.files === 0 && !overview.apply.applied && (
        <div className="empty">
          <p className="empty-title">No commits yet</p>
          <p className="muted">The agent's commits show up here as subtasks while it works.</p>
        </div>
      )}

      {overview.siblings.length > 0 && <Siblings siblings={overview.siblings} projectId={projectId} />}
    </section>
  );
}
