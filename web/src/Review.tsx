import { useNavigate, useRouter } from "@tanstack/react-router";
import { Fragment, useEffect, useId, useMemo, useRef, useState } from "react";
import { Comment, DiffLine, Hunk, SessionDetail, Side } from "./api";
import { announce } from "./Announcer";
import { SizeCounts } from "./Commits";
import { CommentActions, CommentBlock, Composer, Placed, placeComments, SubmitDialog, useCommentActions } from "./Comments";
import { useShortcuts } from "./keys";
import { deriveSteps, rowInStep, StepSearch } from "./steps";

type Walk = { hunk: number; step: number };

type Composing = { hunk: string; line: number; side: Side };

const maxQuoteCharacters = 200;

function quoteOf(line: DiffLine): string {
  const text = `${line.kind === "add" ? "+" : line.kind === "remove" ? "-" : " "} ${line.text}`;
  const characters = [...text];
  return characters.length > maxQuoteCharacters ? `${characters.slice(0, maxQuoteCharacters).join("")}…` : text;
}

function anchorOf(line: DiffLine): { line: number; side: Side } {
  return line.kind === "remove" ? { line: line.old ?? 0, side: "old" } : { line: line.new ?? 0, side: "new" };
}

function sitsOn(comment: Comment, line: DiffLine): boolean {
  const anchor = anchorOf(line);
  return comment.line > 0 && comment.line === anchor.line && comment.side === anchor.side && comment.quote === quoteOf(line);
}

function clampWalk(walk: Walk | null, counts: number[]): Walk | null {
  if (!walk || walk.hunk >= counts.length) return null;
  return { hunk: walk.hunk, step: Math.min(walk.step, counts[walk.hunk]) };
}

function restoreWalk(search: StepSearch, counts: number[]): Walk | null {
  return clampWalk(search.hunk === undefined ? null : { hunk: search.hunk - 1, step: search.step ?? 1 }, counts);
}

const recommendedCommitLines = 250;

function groupByFile(hunks: Hunk[]): { file: string; hunks: Hunk[] }[] {
  const files: { file: string; hunks: Hunk[] }[] = [];
  for (const hunk of hunks) {
    const last = files.at(-1);
    if (last && last.file === hunk.file) {
      last.hunks.push(hunk);
    } else {
      files.push({ file: hunk.file, hunks: [hunk] });
    }
  }
  return files;
}

function plural(count: number, word: string): string {
  return `${count} ${word}${count === 1 ? "" : "s"}`;
}

function rangeLabel(hunk: Hunk): string {
  const [label, start, count] = hunk.new_count > 0 ? ["line", hunk.new_start, hunk.new_count] : ["removed line", hunk.old_start, hunk.old_count];
  return count === 1 ? `${label} ${start}` : `${label}s ${start}–${start + count - 1}`;
}

export function viewLabel(session: SessionDetail): string {
  if (session.selected === "uncommitted") return "Uncommitted changes";
  if (session.commit) return `Commit ${session.commit.id.slice(0, 7)}`;
  return "No commits yet";
}

function useRefresh() {
  const router = useRouter();
  const [busy, setBusy] = useState(false);

  async function refresh() {
    setBusy(true);
    try {
      await router.invalidate();
      announce("Refreshed");
    } finally {
      setBusy(false);
    }
  }

  return { busy, refresh };
}

const scrolledPastPixels = 24;

function indexOfCurrent(elements: Element[]): number {
  const focused = elements.findIndex((element) => element.contains(document.activeElement));
  if (focused !== -1) return focused;
  return elements.reduce((current, element, index) => (element.getBoundingClientRect().top <= scrolledPastPixels ? index : current), -1);
}

function moveTo(selector: string, direction: 1 | -1, noun: string, focusSelector: string) {
  const elements = [...document.querySelectorAll<HTMLElement>(selector)];
  if (elements.length === 0) {
    announce(`No ${noun.toLowerCase()}s to move through`);
    return;
  }
  const position = Math.min(elements.length - 1, Math.max(0, indexOfCurrent(elements) + direction));
  const target = elements[position];
  target.querySelector<HTMLElement>(focusSelector)?.focus({ preventScroll: true });
  target.scrollIntoView({ block: "start" });
  announce(`${noun} ${position + 1} of ${elements.length}`);
}

export function Review({ session, projectId }: { session: SessionDetail; projectId: string }) {
  const { commit, hunks, unshown, selected } = session;
  const previousSelected = useRef(selected);
  const section = useRef<HTMLElement>(null);
  const { busy, refresh } = useRefresh();
  const router = useRouter();
  const navigate = useNavigate();
  const counts = useMemo(() => hunks.map((hunk) => deriveSteps(hunk.lines).count), [hunks]);
  const [walk, setWalk] = useState<Walk | null>(() => restoreWalk(router.state.location.search as StepSearch, counts));
  const walkRef = useRef(walk);
  const active = clampWalk(walk, counts);
  const actions = useCommentActions(projectId, session.id);
  const placedByHunk = useMemo(() => placeComments(session.draft, session.reviews), [session.draft, session.reviews]);
  const [composing, setComposing] = useState<Composing | null>(null);
  const [submitOpen, setSubmitOpen] = useState(false);
  const opener = useRef<HTMLElement | null>(null);

  useEffect(() => {
    const restored = restoreWalk(router.state.location.search as StepSearch, counts);
    walkRef.current = restored;
    setWalk(restored);
    setComposing(null);
  }, [selected]);

  function startComment(next: Composing) {
    opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    setComposing(next);
  }

  function stopComment() {
    setComposing(null);
    requestAnimationFrame(() => {
      if (opener.current?.isConnected) opener.current.focus({ preventScroll: true });
    });
  }

  async function saveComment(text: string) {
    if (!composing) return;
    await actions.add({ commit: selected, hunk: composing.hunk, line: composing.line, side: composing.side, text });
    stopComment();
  }

  function commentOnCurrent() {
    if (hunks.length === 0) {
      announce("No hunks to comment on");
      return;
    }
    const current = clampWalk(walkRef.current, counts);
    if (current) {
      const hunk = hunks[current.hunk];
      const { stepOf } = deriveSteps(hunk.lines);
      const line = hunk.lines.find((_, index) => stepOf[index] === current.step);
      if (line) {
        startComment({ hunk: hunk.id, ...anchorOf(line) });
        return;
      }
    }
    const position = Math.max(0, indexOfCurrent([...document.querySelectorAll(".hunk")]));
    startComment({ hunk: hunks[position].id, line: 0, side: "" });
  }

  function goTo(next: Walk | null) {
    walkRef.current = next;
    setWalk(next);
    navigate({
      to: "/p/$projectId/s/$sessionId",
      params: { projectId, sessionId: session.id },
      search: (previous) => ({ ...previous, hunk: next ? next.hunk + 1 : undefined, step: next?.step }),
      replace: true,
      resetScroll: false,
      viewTransition: false,
    });
    if (next) announce(`Step ${next.step} of ${counts[next.hunk]}, hunk ${next.hunk + 1} of ${hunks.length}`);
  }

  function stepBy(direction: 1 | -1) {
    if (hunks.length === 0) {
      announce("No hunks to step through");
      return;
    }
    const current = clampWalk(walkRef.current, counts);
    if (!current) {
      if (direction > 0) goTo({ hunk: Math.max(0, indexOfCurrent([...document.querySelectorAll(".hunk")])), step: 1 });
      else announce("Not stepping. Press j to step through the changes.");
    } else if (direction > 0) {
      if (current.step < counts[current.hunk]) goTo({ hunk: current.hunk, step: current.step + 1 });
      else if (current.hunk + 1 < hunks.length) goTo({ hunk: current.hunk + 1, step: 1 });
      else announce("Last step");
    } else if (current.step > 1) {
      goTo({ hunk: current.hunk, step: current.step - 1 });
    } else if (current.hunk > 0) {
      goTo({ hunk: current.hunk - 1, step: counts[current.hunk - 1] });
    } else {
      announce("First step");
    }
  }

  function moveHunk(direction: 1 | -1) {
    const current = clampWalk(walkRef.current, counts);
    if (current) goTo({ hunk: Math.min(hunks.length - 1, Math.max(0, current.hunk + direction)), step: 1 });
    else moveTo(".hunk", direction, "Hunk", ".diff-scroll");
  }

  function leave() {
    const current = clampWalk(walkRef.current, counts);
    goTo(null);
    announce("Left step mode");
    requestAnimationFrame(() => document.querySelectorAll<HTMLElement>(".hunk")[current?.hunk ?? 0]?.querySelector<HTMLElement>(".diff-scroll")?.focus({ preventScroll: true }));
  }

  function start() {
    stepBy(1);
    requestAnimationFrame(() => document.querySelector<HTMLElement>(".stepbar .next")?.focus());
  }

  useShortcuts([
    { id: "file-previous", group: "Files", label: "Previous file", keys: ["{"], run: () => moveTo(".file", -1, "File", ".file-name") },
    { id: "file-next", group: "Files", label: "Next file", keys: ["}"], run: () => moveTo(".file", 1, "File", ".file-name") },
    { id: "hunk-next", group: "Hunks", label: "Next hunk", keys: ["J"], run: () => moveHunk(1) },
    { id: "hunk-previous", group: "Hunks", label: "Previous hunk", keys: ["K"], run: () => moveHunk(-1) },
    { id: "step-next", group: "Steps", label: "Next step (starts stepping at the current hunk)", keys: ["j"], run: () => stepBy(1) },
    { id: "step-previous", group: "Steps", label: "Previous step", keys: ["k"], run: () => stepBy(-1) },
    ...(active ? [{ id: "step-leave", group: "Steps" as const, label: "Leave step mode", keys: ["Escape"], run: leave }] : []),
    { id: "comment", group: "Comments", label: "Comment on the current step, or on the current hunk", keys: ["c"], run: commentOnCurrent },
    { id: "submit-review", group: "Comments", label: "Submit your comments for revision", keys: ["S"], run: () => setSubmitOpen(true) },
    { id: "refresh", group: "Refresh", label: "Refresh the changes", keys: ["R"], run: refresh },
  ]);

  useEffect(() => {
    if (previousSelected.current !== selected) {
      previousSelected.current = selected;
      const top = section.current?.getBoundingClientRect().top ?? 0;
      if (top < 0 || top > window.innerHeight * 0.6) {
        section.current?.scrollIntoView({ block: "start" });
      }
    }
  }, [selected]);

  const isUncommitted = selected === "uncommitted";
  const files = groupByFile(hunks);
  const added = hunks.reduce((sum, hunk) => sum + hunk.added, 0);
  const removed = hunks.reduce((sum, hunk) => sum + hunk.removed, 0);
  const summary = commit ? session.commits.find((candidate) => candidate.id === commit.id) : undefined;
  const changedLines = isUncommitted ? session.uncommitted.added + session.uncommitted.removed : summary ? summary.added + summary.removed : 0;
  const large = isUncommitted ? session.uncommitted.large : (summary?.large ?? false);
  const explained = hunks.filter((hunk) => hunk.why).length;
  const inAgentOrder = hunks.some((hunk) => hunk.order > 0);

  return (
    <section className="review" id="diff" tabIndex={-1} ref={section} aria-labelledby="review-title">
      <div className="review-head">
        <h3 id="review-title" tabIndex={-1}>
          {isUncommitted && "Uncommitted changes"}
          {commit && (
            <>
              <code className="chip" title={commit.id}>
                {commit.id.slice(0, 7)}
              </code>{" "}
              {commit.subject}
            </>
          )}
          {!isUncommitted && !commit && "Nothing to review yet"}
        </h3>
        <div className="review-actions">
          {!active && hunks.length > 0 && (
            <button type="button" className="secondary" onClick={start}>
              Step through
            </button>
          )}
          <button type="button" className="secondary" onClick={refresh} disabled={busy}>
            {busy ? "Refreshing..." : "Refresh"}
          </button>
          <button type="button" onClick={() => setSubmitOpen(true)}>
            Submit for revision{session.draft.comments.length > 0 && ` (${session.draft.comments.length})`}
          </button>
        </div>
      </div>

      {!isUncommitted && !commit && (
        <div className="empty">
          <p className="empty-title">No commits yet, and nothing uncommitted</p>
          <p className="muted">When the agent edits files or commits in the worktree, press Refresh to see its changes.</p>
        </div>
      )}

      {isUncommitted && <p className="muted">Changes in the worktree that are not committed yet, including new files. Press Refresh to see newer edits.</p>}
      {commit?.body && <p className="commit-body">{commit.body}</p>}
      {summary?.merge && <p className="muted">A merge commit. It shows what the merge brought into this branch, compared with the branch before the merge.</p>}
      {large && (
        <p className="note">
          {plural(changedLines, "changed line")} is over the recommended {recommendedCommitLines} for one commit. It may be easier to review as smaller commits.
        </p>
      )}

      {(isUncommitted || commit) &&
        (hunks.length > 0 ? (
          <p className="muted summary">
            {plural(hunks.length, "hunk")} in {plural(new Set(hunks.map((hunk) => hunk.file)).size, "file")} · <SizeCounts added={added} removed={removed} />
            {!isUncommitted && <> · {explained === 0 ? "none explained" : `${explained} of ${hunks.length} explained`}</>}
            {inAgentOrder && " · in the order the agent chose"}
          </p>
        ) : (
          <div className="empty">
            <p className="empty-title">{isUncommitted ? "Nothing uncommitted" : "No line changes to show"}</p>
            <p className="muted">{isUncommitted ? "The worktree matches its latest commit." : "This commit changes no lines that can be shown as hunks."}</p>
          </div>
        ))}

      {active && (
        <div className="stepbar" role="group" aria-label="Step through the changes">
          <span className="stepbar-progress">
            Step {active.step} of {counts[active.hunk]} · Hunk {active.hunk + 1} of {hunks.length}
          </span>
          <span className="muted stepbar-where">
            {hunks[active.hunk].file}, {rangeLabel(hunks[active.hunk])}
          </span>
          <span className="stepbar-buttons">
            <button type="button" className="secondary" onClick={() => stepBy(-1)}>
              Previous <kbd>k</kbd>
            </button>
            <button type="button" className="secondary next" onClick={() => stepBy(1)}>
              Next <kbd>j</kbd>
            </button>
            <button type="button" className="secondary" onClick={leave}>
              Done <kbd>Esc</kbd>
            </button>
          </span>
          {hunks[active.hunk].why && (
            <p className="stepbar-why">
              <span className="why-label">Why</span> {hunks[active.hunk].why}
            </p>
          )}
        </div>
      )}

      {files.map((file, fileIndex) => (
        <article className="file" key={`${fileIndex}:${file.file}`}>
          <h4 className="file-name" tabIndex={-1}>
            <code>{file.file}</code>
          </h4>
          {file.hunks.map((hunk) => (
            <HunkView
              key={hunk.id}
              hunk={hunk}
              stepping={active && hunks[active.hunk] === hunk ? active.step : undefined}
              missingWhy={isUncommitted || hunk.why ? null : explained > 0 ? "warn" : "quiet"}
              placed={placedByHunk.get(hunk.id) ?? []}
              composing={composing?.hunk === hunk.id ? composing : null}
              onCompose={(line, side) => startComment({ hunk: hunk.id, line, side })}
              onSave={saveComment}
              onCancel={stopComment}
              actions={actions}
            />
          ))}
        </article>
      ))}

      {unshown.length > 0 && (
        <div className="unshown">
          <h4>Not shown as hunks</h4>
          <ul>
            {unshown.map((item) => (
              <li key={item.file}>
                <code>{item.file}</code> <span className="muted">{item.reason}</span>
              </li>
            ))}
          </ul>
        </div>
      )}

      <SubmitDialog key={session.id} draft={session.draft} open={submitOpen} onClose={() => setSubmitOpen(false)} actions={actions} />
    </section>
  );
}

function HunkView({
  hunk,
  stepping,
  missingWhy,
  placed,
  composing,
  onCompose,
  onSave,
  onCancel,
  actions,
}: {
  hunk: Hunk;
  stepping?: number;
  missingWhy: "warn" | "quiet" | null;
  placed: Placed[];
  composing: Composing | null;
  onCompose: (line: number, side: Side) => void;
  onSave: (text: string) => Promise<void>;
  onCancel: () => void;
  actions: CommentActions;
}) {
  const headingId = useId();
  const label = rangeLabel(hunk);
  const table = useRef<HTMLTableElement>(null);
  const { stepOf } = useMemo(() => deriveSteps(hunk.lines), [hunk.lines]);
  const onHunk = placed.filter((item) => !hunk.lines.some((line) => sitsOn(item.comment, line)));

  useEffect(() => {
    const row = table.current?.querySelector("tr.current");
    if (!row) return;
    const { top, bottom } = row.getBoundingClientRect();
    if (top < 96 || bottom > window.innerHeight - 96) row.scrollIntoView({ block: "center" });
  }, [stepping]);

  return (
    <div className={`hunk${stepping === undefined ? "" : " stepping"}`}>
      <p className="hunk-head" id={headingId}>
        <span className="hunk-range">{label.charAt(0).toUpperCase() + label.slice(1)}</span>
        <span className="add-text">+{hunk.added}</span>
        <span className="remove-text">−{hunk.removed}</span>
        <span className="muted">{plural(hunk.size, "line")}</span>
        {hunk.oversized && <span className="badge">oversized</span>}
        {missingWhy && <span className={`tag${missingWhy === "warn" ? " warn-tag" : ""}`}>no why</span>}
        <code className="hunk-id" title="Hunk id, the one stile hunks and stile annotate use">
          {hunk.id}
        </code>
        <button type="button" className="secondary hunk-comment" onClick={() => onCompose(0, "")} aria-label={`Comment on ${hunk.file}, ${label}`}>
          Comment
        </button>
      </p>
      {hunk.why && (
        <div className="why">
          <p>
            <span className="why-label">Why</span> {hunk.why}
          </p>
          {hunk.alt_rejected && (
            <p>
              <span className="why-label">Rejected</span> {hunk.alt_rejected}
            </p>
          )}
        </div>
      )}
      {(onHunk.length > 0 || composing?.line === 0) && (
        <div className="comments">
          {onHunk.map((item) => (
            <CommentBlock key={item.comment.id} placed={item} actions={actions} />
          ))}
          {composing?.line === 0 && <Composer label={`Comment on ${hunk.file}, ${label}`} onSave={onSave} onCancel={onCancel} />}
        </div>
      )}
      <div className="diff-scroll" role="region" aria-label={`${hunk.file}, ${label}`} tabIndex={0}>
        <table className="diff" ref={table}>
          <tbody>
            {hunk.lines.map((line, index) => {
              const row = rowInStep(line, stepOf[index], stepping);
              if (!row) return null;
              const changed = row.kind !== "context";
              const anchor = anchorOf(line);
              const onOldSide = line.kind === "remove";
              const rowComments = placed.filter((item) => sitsOn(item.comment, line));
              const composingHere = composing !== null && composing.line > 0 && composing.line === anchor.line && composing.side === anchor.side;
              const commentOnLine = () => onCompose(anchor.line, anchor.side);
              return (
                <Fragment key={index}>
                  <tr className={`${row.kind}${row.current ? " current" : ""}`}>
                    <td className={onOldSide ? "num commentable" : "num"} onClick={onOldSide ? commentOnLine : undefined} title={onOldSide ? "Comment on this line" : undefined}>
                      {line.old}
                    </td>
                    <td className={onOldSide ? "num" : "num commentable"} onClick={onOldSide ? undefined : commentOnLine} title={onOldSide ? undefined : "Comment on this line"}>
                      {line.new}
                    </td>
                    <td className="mark">
                      <span aria-hidden="true">{row.kind === "add" ? "+" : row.kind === "remove" ? "−" : ""}</span>
                      {changed && <span className="sr-only">{row.kind === "add" ? "added" : "removed"}</span>}
                    </td>
                    <td className="code">{line.text}</td>
                  </tr>
                  {(rowComments.length > 0 || composingHere) && (
                    <tr className="comment-row">
                      <td colSpan={4}>
                        <div className="comments">
                          {rowComments.map((item) => (
                            <CommentBlock key={item.comment.id} placed={item} actions={actions} />
                          ))}
                          {composingHere && <Composer label={`Comment on line ${anchor.line} of ${hunk.file}`} onSave={onSave} onCancel={onCancel} />}
                        </div>
                      </td>
                    </tr>
                  )}
                </Fragment>
              );
            })}
          </tbody>
        </table>
      </div>
    </div>
  );
}
