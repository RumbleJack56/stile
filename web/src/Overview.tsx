import { Link } from "@tanstack/react-router";
import { useRef } from "react";
import { changesOf, heldNote, toAccept, useAcceptChanges } from "./accept";
import { OverviewCommit, OverviewHunk, Reviewable, SessionDetail, SessionOverview, UNCOMMITTED } from "./api";
import { placeComments } from "./Comments";
import { copyToClipboard } from "./CopyButton";
import { capitalize, fileName, plural, rangeLabel } from "./diffLines";
import { Fraction } from "./Fraction";
import { FilePath } from "./HunkView";
import { Icon } from "./Icons";
import { AcceptedMark } from "./Commits";
import { NextStep } from "./NextStep";
import { usePaletteItems } from "./palette";
import { Prose } from "./Prose";
import { LatestRound } from "./Rounds";

function fileCount(changes: Reviewable[]): number {
  return new Set(changes.map((change) => change.file)).size;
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
  const changes = changesOf(commit);
  if (changes.length > 0) {
    const accepted = changes.filter((change) => change.accepted).length;
    statuses.push(accepted === changes.length ? { text: "everything accepted", tone: "done" } : { text: `${accepted} of ${changes.length} accepted`, tone: "plain" });
  }
  const placed = placeComments(session, commit.id);
  const comments = commit.hunks.flatMap((hunk) => placed.get(hunk.id) ?? []);
  const drafted = comments.filter(({ round }) => round === null).length;
  if (drafted > 0) statuses.push({ text: `${plural(drafted, "draft comment")}, not sent`, tone: "plain" });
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
                  <>
                    <span className="sr-only">{index + 1}, </span>
                    <AcceptedMark />
                  </>
                ) : (
                  index + 1
                )}
              </td>
              <td className="process-where">
                <Link to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId }} search={{ commit: commitId, hunk: index + 1 }} className="process-link" title={`Open ${hunk.file}, ${rangeLabel(hunk)}`}>
                  <code>{fileName(hunk.file)}</code>{" "}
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

function SubtaskCard({ commit, number, total, session, projectId }: { commit: OverviewCommit; number: number; total: number; session: SessionDetail; projectId: string }) {
  const statuses = statusOf(commit, session);
  const accept = useAcceptChanges(projectId, session.id);
  const card = useRef<HTMLLIElement>(null);
  const changes = changesOf(commit);
  const { free, held } = toAccept(commit, session);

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
            {plural(changes.length, "change")} · {plural(fileCount(changes), "file")}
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
          {free.length > 0 && (
            <button
              type="button"
              className="text-button"
              onClick={() => accept({ [commit.id]: free }, `Accepted ${plural(free.length, "change")} of subtask ${number}${heldNote(held)}`, () => card.current?.querySelector("h3 a") ?? null)}
            >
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
