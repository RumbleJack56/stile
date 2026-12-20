import { useNavigate, useRouter } from "@tanstack/react-router";
import { ReactNode, useEffect, useMemo, useRef, useState } from "react";
import { SessionDetail } from "./api";
import { announce, toast } from "./Announcer";
import { placeComments, SubmitDialog, useCommentActions } from "./Comments";
import { SizeCounts, useCommitMoves } from "./Commits";
import { anchorOf, groupByFile, plural, rangeLabel, recommendedCommitLines } from "./diffLines";
import { Composing, HunkView } from "./HunkView";
import { useShortcuts } from "./keys";
import { KeyHint } from "./KeyHint";
import { useBindings } from "./keymap";
import { Icon } from "./Icons";
import { HunkRow, Navigator } from "./Navigator";
import { Prose } from "./Prose";
import { usePaletteItems } from "./palette";
import { currentIndex } from "./reading";
import { flashArrival, moveTo } from "./reviewMoves";
import { clampWalk, deriveSteps, restoreWalk, StepSearch, Walk } from "./steps";
import { useRefresh } from "./useRefresh";

export function Review({ session, projectId, empty }: { session: SessionDetail; projectId: string; empty?: ReactNode }) {
  const { commit, hunks, unshown, selected } = session;
  const previousSelected = useRef(selected);
  const section = useRef<HTMLElement>(null);
  const { refresh } = useRefresh();
  const router = useRouter();
  const navigate = useNavigate();
  const counts = useMemo(() => hunks.map((hunk) => deriveSteps(hunk.lines).count), [hunks]);
  const [walk, setWalk] = useState<Walk | null>(() => restoreWalk(router.state.location.search as StepSearch, counts));
  const walkRef = useRef(walk);
  const active = clampWalk(walk, counts);
  const actions = useCommentActions(projectId, session.id);
  const binding = useBindings();
  const placedByHunk = useMemo(() => placeComments(session.draft, session.reviews), [session.draft, session.reviews]);
  const [composing, setComposing] = useState<Composing | null>(null);
  const draftText = useRef("");
  const lastView = useRef({ selected, hunks });
  const [submitOpen, setSubmitOpen] = useState(false);
  const opener = useRef<HTMLElement | null>(null);
  const commitsNav = useRef<HTMLElement>(null);
  useCommitMoves(projectId, session, commitsNav);

  const newestCommit = session.commits[0];
  const seenNewest = useRef({ session: session.id, commit: newestCommit?.id });

  useEffect(() => {
    const seen = seenNewest.current;
    if (seen.session === session.id && newestCommit && newestCommit.id !== seen.commit) {
      toast(`New commit ${newestCommit.id.slice(0, 7)}: ${newestCommit.subject}`);
    }
    seenNewest.current = { session: session.id, commit: newestCommit?.id };
  }, [session.id, newestCommit?.id]);

  useEffect(() => {
    if (!selected || (router.state.location.search as { commit?: string }).commit) return;
    navigate({
      to: "/p/$projectId/s/$sessionId",
      params: { projectId, sessionId: session.id },
      search: (previous) => ({ ...previous, commit: selected }),
      replace: true,
      resetScroll: false,
      viewTransition: false,
    });
  }, [selected, session.id]);

  useEffect(() => {
    const restored = restoreWalk(router.state.location.search as StepSearch, counts);
    walkRef.current = restored;
    setWalk(restored);
    setComposing(null);
  }, [selected]);

  useEffect(() => {
    const before = lastView.current;
    lastView.current = { selected, hunks };
    if (!composing || before.selected !== selected || hunks.some((hunk) => hunk.id === composing.hunk)) return;
    const old = before.hunks.find((hunk) => hunk.id === composing.hunk);
    const sameFile = old ? hunks.filter((hunk) => hunk.file === old.file) : [];
    if (!old || sameFile.length === 0) {
      draftText.current = "";
      setComposing(null);
      toast("The code you were commenting on is gone, so the comment was dropped");
      return;
    }
    const ordinal = before.hunks.filter((hunk) => hunk.file === old.file).indexOf(old);
    setComposing({ hunk: sameFile[Math.min(ordinal, sameFile.length - 1)].id, line: 0, side: "" });
    toast("The code changed under your comment, so it now points at the whole hunk");
  }, [hunks]);

  function startComment(next: Composing) {
    opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    draftText.current = "";
    setComposing(next);
  }

  function stopComment() {
    draftText.current = "";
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
    const position = Math.max(0, currentIndex([...document.querySelectorAll(".hunk")]));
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
      if (direction > 0) goTo({ hunk: Math.max(0, currentIndex([...document.querySelectorAll(".hunk")])), step: 1 });
      else announce("Not stepping. Press s to step through the changes.");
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

  function jumpToHunk(index: number) {
    if (clampWalk(walkRef.current, counts)) {
      goTo({ hunk: index, step: 1 });
      return;
    }
    const element = document.querySelectorAll<HTMLElement>(".hunk")[index];
    if (!element) return;
    element.querySelector<HTMLElement>(".diff-scroll")?.focus({ preventScroll: true });
    element.scrollIntoView({ block: "start" });
    flashArrival(element);
    announce(`Hunk ${index + 1} of ${hunks.length}`);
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
    { id: "file-previous", run: () => moveTo(".file", -1, "File", ".file-name") },
    { id: "file-next", run: () => moveTo(".file", 1, "File", ".file-name") },
    { id: "hunk-next", run: () => (active ? stepBy(1) : moveHunk(1)) },
    { id: "hunk-previous", run: () => (active ? stepBy(-1) : moveHunk(-1)) },
    { id: "step", run: active ? leave : start },
    ...(active ? [{ id: "step-leave" as const, run: leave }] : []),
    { id: "comment", run: commentOnCurrent },
    { id: "submit-review", run: () => setSubmitOpen(true) },
    { id: "refresh", run: refresh },
  ]);

  const isUncommitted = selected === "uncommitted";
  const emptyShown = !isUncommitted && !commit && Boolean(empty);
  const files = groupByFile(hunks);
  const added = hunks.reduce((sum, hunk) => sum + hunk.added, 0);
  const removed = hunks.reduce((sum, hunk) => sum + hunk.removed, 0);
  const summary = commit ? session.commits.find((candidate) => candidate.id === commit.id) : undefined;
  const changedLines = isUncommitted ? session.uncommitted.added + session.uncommitted.removed : summary ? summary.added + summary.removed : 0;
  const large = isUncommitted ? session.uncommitted.large : (summary?.large ?? false);
  const explained = hunks.filter((hunk) => hunk.why).length;
  const inAgentOrder = hunks.some((hunk) => hunk.order > 0);
  const rows: HunkRow[] = hunks.map((hunk, index) => ({
    hunk,
    index,
    comments: placedByHunk.get(hunk.id)?.length ?? 0,
    missingWhy: !isUncommitted && !hunk.why && explained > 0,
  }));

  usePaletteItems([
    { id: "act-submit", group: "Actions", label: "Submit for revision", keys: binding("submit-review"), icon: "send", run: () => setSubmitOpen(true) },
    { id: "act-refresh", group: "Actions", label: "Refresh changes", keys: binding("refresh"), icon: "refresh", run: refresh },
    { id: "act-step", group: "Actions", label: active ? "Leave step mode" : "Step through changes", keys: binding("step"), icon: "steps", run: active ? leave : start },
    ...files.map((file) => ({
      id: `file-${file.file}`,
      group: "Files" as const,
      label: file.file,
      detail: plural(file.hunks.length, "hunk"),
      icon: "file" as const,
      run: () => jumpToHunk(hunks.indexOf(file.hunks[0])),
    })),
    ...hunks.map((hunk, index) => ({
      id: `hunk-${hunk.id}`,
      group: "Hunks" as const,
      label: `${hunk.file}, ${rangeLabel(hunk)}`,
      detail: hunk.why ? `${hunk.id} · ${hunk.why}` : hunk.id,
      icon: "hunk" as const,
      run: () => jumpToHunk(index),
    })),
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

  return (
    <>
      {!empty && <Navigator projectId={projectId} session={session} rows={rows} steppingHunk={active ? active.hunk : null} commitsNav={commitsNav} onJump={jumpToHunk} />}

      <section className="review" id="diff" tabIndex={-1} ref={section} aria-labelledby={emptyShown ? undefined : "review-title"} aria-label={emptyShown ? "Start an agent" : undefined}>
        {!emptyShown && (
          <div className="review-head">
            <h2 id="review-title" tabIndex={-1}>
              {isUncommitted && "Uncommitted changes"}
              {commit && (
                <>
                  {commit.subject}{" "}
                  <code className="chip" title={commit.id}>
                    {commit.id.slice(0, 7)}
                  </code>
                </>
              )}
              {!isUncommitted && !commit && "Nothing to review yet"}
            </h2>
            {(hunks.length > 0 || session.draft.comments.length > 0) && (
              <div className="review-actions">
                {hunks.length > 0 && !active && (
                  <button type="button" className="secondary" onClick={start}>
                    <Icon name="steps" size={15} />
                    Step through
                    <KeyHint action="step" />
                  </button>
                )}
                <button type="button" className={composing ? "secondary" : undefined} onClick={() => setSubmitOpen(true)}>
                  Submit for revision{session.draft.comments.length > 0 && ` (${session.draft.comments.length})`}
                </button>
              </div>
            )}
          </div>
        )}

        {emptyShown && empty}
        {!isUncommitted && !commit && !empty && (
          <div className="empty">
            <p className="empty-title">No commits yet, and nothing uncommitted</p>
            <p className="muted">When the agent edits files or commits in the worktree, press Refresh to see its changes.</p>
          </div>
        )}

        {commit?.body && <Prose text={commit.body} className="commit-body" />}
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
                Previous <KeyHint action="hunk-previous" />
              </button>
              <button type="button" className="secondary next" onClick={() => stepBy(1)}>
                Next <KeyHint action="hunk-next" />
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
            <h3 className="file-name" tabIndex={-1}>
              <code>
                <span className="file-dir">{file.file.slice(0, file.file.lastIndexOf("/") + 1)}</span>
                {file.file.slice(file.file.lastIndexOf("/") + 1)}
              </code>
            </h3>
            {file.hunks.map((hunk) => (
              <HunkView
                key={hunk.id}
                hunk={hunk}
                stepping={active && hunks[active.hunk] === hunk ? active.step : undefined}
                missingWhy={isUncommitted || hunk.why ? null : explained > 0 ? "warn" : "quiet"}
                placed={placedByHunk.get(hunk.id) ?? []}
                composing={composing?.hunk === hunk.id ? composing : null}
                onCompose={(line, side) => startComment({ hunk: hunk.id, line, side })}
                draft={draftText.current}
                onDraft={(text) => {
                  draftText.current = text;
                }}
                onSave={saveComment}
                onCancel={stopComment}
                actions={actions}
              />
            ))}
          </article>
        ))}

        {unshown.length > 0 && (
          <div className="unshown">
            <h3>Not shown as hunks</h3>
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
    </>
  );
}
