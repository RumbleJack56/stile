import { Link, useNavigate, useRouter } from "@tanstack/react-router";
import { useEffect, useMemo, useRef, useState } from "react";
import { Switch } from "./Segmented";
import { ActivityStatus, conflictLabel } from "./Activity";
import { Reviewable, SessionDetail, UNCOMMITTED, setAccepted } from "./api";
import { announce, toast } from "./Announcer";
import { isOpen, placeComments, SubmitDialog, useCommentActions, useComposer } from "./Comments";
import { showsUncommitted, useCommitMoves } from "./Commits";
import { anchorOf, fileName, groupByFile, plural, rangeLabel, recommendedCommitLines } from "./diffLines";
import { FileChanges } from "./FileChanges";
import { HunkFocus, HunkView } from "./HunkView";
import { Icon } from "./Icons";
import { useShortcuts } from "./keys";
import { KeyHint } from "./KeyHint";
import { useBindings } from "./keymap";
import { focusOverview, PageHeading } from "./Page";
import { HunkRow, Navigator } from "./Navigator";
import { Fraction } from "./Fraction";
import { Prose } from "./Prose";
import { usePaletteItems } from "./palette";
import { TopSlot } from "./Shell";
import { ReviewMode, commitIn, deriveSteps, useWalk } from "./steps";
import { subtaskNumber } from "./subtasks";
import { useRefresh } from "./useRefresh";

const nearHunks = 2;
const confirmAcceptMs = 4000;
const afterMoveAnnouncementMs = 400;

function ModeSwitch({ mode, onChange }: { mode: ReviewMode; onChange: (mode: ReviewMode) => void }) {
  const binding = useBindings()("step");
  return (
    <Switch
      label={`Review mode (${binding} switches)`}
      title={`Press ${binding} to switch`}
      value={mode}
      options={[
        { value: "hunks", label: "Hunks" },
        { value: "steps", label: "Steps" },
      ]}
      onChange={onChange}
    />
  );
}

export function Review({ session, projectId, replaced }: { session: SessionDetail; projectId: string; replaced?: string }) {
  const { commit, hunks, file_changes: fileChanges, selected } = session;
  const archived = Boolean(session.archived);
  const previousSelected = useRef(selected);
  const section = useRef<HTMLElement>(null);
  const { refresh } = useRefresh();
  const router = useRouter();
  const navigate = useNavigate();
  const { walkRef, unseen, follow, counts, current, mode, stepping, move, moveFile, jumpToHunk, switchMode } = useWalk(projectId, session.id, hunks, selected, replaced);
  const actions = useCommentActions(projectId, session.id);
  const binding = useBindings();
  const placedByHunk = useMemo(() => placeComments(session, selected), [session, selected]);
  const [submitOpen, setSubmitOpen] = useState(false);
  const [overall, setOverall] = useState(session.draft.overall);
  const { composing, draftText, startComment, stopComment, saveComment } = useComposer(actions, session, replaced, follow, addToNote);
  const [showAll, setShowAll] = useState(false);
  const confirmAccept = useRef<{ hunk: string; until: number } | null>(null);
  const dismissWarning = useRef(() => {});
  const commitsNav = useRef<HTMLElement>(null);
  useCommitMoves(projectId, session, commitsNav);

  const newestCommit = session.commits[0];
  const seenNewest = useRef(newestCommit?.id);

  useEffect(() => {
    if (!replaced && newestCommit && newestCommit.id !== seenNewest.current) {
      toast(`New commit ${newestCommit.id.slice(0, 7)}: ${newestCommit.subject}`);
    }
    seenNewest.current = newestCommit?.id;
  }, [newestCommit?.id]);

  useEffect(() => {
    if (replaced) return;
    setShowAll(false);
    if (previousSelected.current !== selected) {
      previousSelected.current = selected;
      const top = section.current?.getBoundingClientRect().top ?? 0;
      if (top < 0 || top > window.innerHeight * 0.6) section.current?.scrollIntoView({ block: "start" });
      if (document.activeElement === document.body) document.getElementById("review-title")?.focus({ preventScroll: true });
    }
  }, [selected]);

  function addToNote(addition: string) {
    setOverall((note) => (note.trim() ? `${note}\n\n${addition}` : addition));
    setSubmitOpen(true);
  }

  function commentOnCurrent() {
    const at = walkRef.current;
    if (hunks.length === 0 || !at) {
      announce("No hunks to comment on");
      return;
    }
    const hunk = hunks[Math.min(at.hunk, hunks.length - 1)];
    if (stepping) {
      const { stepOf } = deriveSteps(hunk.lines);
      const line = hunk.lines.find((_, index) => stepOf[index] === at.step);
      if (line) {
        startComment({ hunk: hunk.id, ...anchorOf(line) });
        return;
      }
    }
    startComment({ hunk: hunk.id, line: 0, side: "" });
  }

  function leaveFile(direction: 1 | -1) {
    const at = walkRef.current;
    const hunk = at && hunks[at.hunk];
    const before = at?.hunk;
    moveFile(direction);
    if (!hunk || selected === UNCOMMITTED || walkRef.current?.hunk === before) return;
    const left = hunks.filter((other) => other.file === hunk.file && !other.accepted).length;
    if (left > 0) setTimeout(() => toast(`${plural(left, "hunk")} in ${fileName(hunk.file)} not accepted yet`), afterMoveAnnouncementMs);
  }

  async function toggleAccepted(index: number) {
    const hunk = hunks[index];
    if (!hunk) return;
    if (selected === UNCOMMITTED) {
      announce("Only committed hunks can be accepted");
      return;
    }
    const open = (placedByHunk.get(hunk.id) ?? []).filter(isOpen).length;
    if (!hunk.accepted && open > 0) {
      const confirmed = confirmAccept.current;
      if (!confirmed || confirmed.hunk !== hunk.id || confirmed.until < Date.now()) {
        confirmAccept.current = { hunk: hunk.id, until: Date.now() + confirmAcceptMs };
        dismissWarning.current = toast(`This hunk has ${plural(open, "open comment")}. Accept it again within ${confirmAcceptMs / 1000} seconds to accept anyway.`, confirmAcceptMs);
        return;
      }
    }
    confirmAccept.current = null;
    dismissWarning.current();
    await saveAccepted(hunk, `Hunk ${index + 1}`);
  }

  async function saveAccepted({ id, accepted }: Reviewable, name: string) {
    try {
      await setAccepted(projectId, session.id, { [selected]: [id] }, !accepted);
      await router.invalidate();
      announce(accepted ? `${name} is no longer accepted` : `${name} accepted`);
    } catch (failure) {
      toast(failure instanceof Error ? failure.message : String(failure));
    }
  }

  function acceptCurrent() {
    const at = walkRef.current;
    if (hunks.length === 0 || !at) {
      announce(fileChanges.length > 0 && !isUncommitted ? "No hunks here. Accept the files with their buttons." : "No hunks to accept");
      return;
    }
    const index = Math.min(at.hunk, hunks.length - 1);
    if (unseen.current === hunks[index].id) {
      unseen.current = undefined;
      dismissWarning.current = toast(`Code changed. Press ${binding("accept")} again to accept this hunk`, confirmAcceptMs);
      return;
    }
    toggleAccepted(index);
  }

  function toggleShowAll() {
    setShowAll((shown) => !shown);
    announce(showAll ? "Showing the current hunk and its neighbours" : `Showing all ${plural(hunks.length, "hunk")}`);
  }

  const goOverview = () => navigate({ to: "/p/$projectId/s/$sessionId", params: { projectId, sessionId: session.id } });

  function leaveOnSubmit() {
    if ([...(section.current?.querySelectorAll<HTMLTextAreaElement>(".composer textarea") ?? [])].some((field) => field.value.trim())) return;
    goOverview().then(focusOverview);
  }

  useShortcuts([
    { id: "file-previous", run: () => leaveFile(-1) },
    { id: "file-next", run: () => leaveFile(1) },
    { id: "hunk-next", run: () => move(1) },
    { id: "hunk-previous", run: () => move(-1) },
    { id: "step", run: () => switchMode(stepping ? "hunks" : "steps") },
    ...(stepping ? [{ id: "step-leave" as const, run: () => switchMode("hunks") }] : []),
    { id: "show-all", run: toggleShowAll },
    ...(archived
      ? []
      : [
          { id: "accept" as const, run: acceptCurrent },
          { id: "comment" as const, run: commentOnCurrent },
          { id: "submit-review" as const, run: () => setSubmitOpen(true) },
        ]),
    { id: "refresh", run: refresh },
    { id: "go-overview", run: goOverview },
  ]);

  const isUncommitted = selected === UNCOMMITTED;
  const hasChanges = hunks.length > 0 || fileChanges.length > 0;
  const { left_out: leftOut = [], left_out_count: leftOutCount = 0 } = session.uncommitted;
  const unnamed = leftOutCount - leftOut.length;
  const notShown = isUncommitted && leftOutCount > 0 ? `${leftOut.join(", ")}${unnamed > 0 ? ` and ${plural(unnamed, "more new file")}` : ""}` : "";
  const summary = commit ? session.commits.find((candidate) => candidate.id === commit.id) : undefined;
  const changedLines = isUncommitted ? session.uncommitted.added + session.uncommitted.removed : summary ? summary.added + summary.removed : 0;
  const large = isUncommitted ? session.uncommitted.large : (summary?.large ?? false);
  const explained = hunks.filter((hunk) => hunk.why).length;
  const number = commit ? subtaskNumber(session.commits, commit.id) : null;
  const unsent = session.draft.comments.length > 0 || Boolean(session.draft.overall);
  const rows: HunkRow[] = hunks.map((hunk, index) => ({
    hunk,
    index,
    comments: placedByHunk.get(hunk.id)?.length ?? 0,
    missingWhy: !isUncommitted && !hunk.why && explained > 0,
  }));

  const oldestFirst = [...session.commits].reverse();
  const position = commit ? oldestFirst.findIndex((candidate) => candidate.id === commit.id) : -1;
  const next = position === -1 ? undefined : oldestFirst[position + 1];
  const nextIsUncommitted = !isUncommitted && position === oldestFirst.length - 1 && showsUncommitted(session);

  const centre = current?.hunk ?? 0;
  const centreId = hunks[centre]?.id;
  useEffect(
    () => () => {
      confirmAccept.current = null;
      dismissWarning.current();
    },
    [centreId, selected],
  );
  const visible = hunks
    .map((hunk, index) => ({ hunk, index }))
    .filter(({ index }) => showAll || Math.abs(index - centre) <= nearHunks);
  const hidden = hunks.length - visible.length;
  const focusOf = (index: number): HunkFocus => (index === centre ? "current" : showAll ? "open" : "near");

  usePaletteItems([
    ...(archived ? [] : [{ id: "act-submit", group: "Actions" as const, label: "Submit for revision", keys: binding("submit-review"), icon: "send" as const, run: () => setSubmitOpen(true) }]),
    { id: "act-refresh", group: "Actions", label: "Refresh changes", keys: binding("refresh"), icon: "refresh", run: refresh },
    { id: "act-step", group: "Actions", label: stepping ? "Switch to hunk mode" : "Switch to step mode", keys: binding("step"), icon: "steps", run: () => switchMode(stepping ? "hunks" : "steps") },
    { id: "act-overview", group: "Actions", label: "Session overview", keys: binding("go-overview"), icon: "sessions", run: goOverview },
    ...groupByFile(hunks).map((file) => ({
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
    if (!selected || commitIn(router.state.location)) return;
    navigate({ to: "/p/$projectId/s/$sessionId", params: { projectId, sessionId: session.id }, search: (previous) => ({ ...previous, commit: selected }), replace: true, resetScroll: false, viewTransition: false });
  }, [selected, session.id]);

  return (
    <>
      <TopSlot>
        <PageHeading>
          <Link to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId: session.id }} activeOptions={{ exact: true }} title={`${session.title} · Session overview (${binding("go-overview")})`}>
            <Icon name="left" size={16} />
            {session.title}
          </Link>
        </PageHeading>
        {!archived && <ActivityStatus projectId={projectId} session={session} />}
        {!archived && (hasChanges || unsent) && (
          <button type="button" className={unsent && !composing && !submitOpen ? "submit-button" : "submit-button secondary"} onClick={() => setSubmitOpen(true)}>
            <span>
              Submit<span className="submit-rest"> for revision</span>
              {session.draft.comments.length > 0 && ` (${session.draft.comments.length})`}
            </span>
          </button>
        )}
      </TopSlot>
      <Navigator projectId={projectId} session={session} rows={rows} currentHunk={current?.hunk ?? null} commitsNav={commitsNav} onJump={jumpToHunk} />

      <section className="review" id="diff" tabIndex={-1} ref={section} aria-labelledby="review-title">
        <header className="subtask-head">
          {session.sync?.state === "needed" && (
            <Link className="subtask-clash" to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId: session.id }}>
              <Icon name="conflict" size={14} />
              {conflictLabel(session.sync)}
            </Link>
          )}
          <h2 id="review-title" tabIndex={-1}>
            {number && <Fraction value={number.number} total={number.total} spoken={`Subtask ${number.number} of ${number.total}:`} title={commit?.id} />}
            <span>{isUncommitted ? "Uncommitted changes" : (commit?.subject ?? "Nothing to review")}</span>
          </h2>
          {commit?.body && <Prose text={commit.body} className="subtask-goal" />}
          {notShown && <p className="muted subtask-goal">Not shown: {notShown}, too big or too many to read here.</p>}
          {!isUncommitted && hunks.length > 0 && explained === 0 && <p className="hunk-why missing">The agent explained none of these hunks.</p>}
          {summary?.merge && <p className="muted">A merge commit. It shows what the merge brought into this branch, compared with the branch before the merge.</p>}
          {large && (
            <p className="note">
              {plural(changedLines, "changed line")} is over the recommended {recommendedCommitLines} for one commit. It may be easier to review as smaller commits.
            </p>
          )}
        </header>

        {!hasChanges && !notShown && (
          <div className="empty">
            <p className="empty-title">{isUncommitted ? "Nothing uncommitted" : "No line changes to show"}</p>
            <p className="muted">{isUncommitted ? "The worktree matches its latest commit." : "This commit changes no lines that can be shown as hunks."}</p>
          </div>
        )}

        {hunks.length > 0 && (
          <ol className={`hunk-stack${showAll ? " all" : ""}`} aria-label={`Hunks, ${hunks.length} in all`}>
            {visible.map(({ hunk, index }) => (
              <HunkView
                key={hunk.id}
                hunk={hunk}
                index={index}
                total={hunks.length}
                focus={focusOf(index)}
                stepping={stepping && index === centre ? current?.step : undefined}
                stepCount={counts[index]}
                missingWhy={rows[index].missingWhy}
                modeSwitch={index === centre ? <ModeSwitch mode={mode} onChange={switchMode} /> : undefined}
                placed={placedByHunk.get(hunk.id) ?? []}
                composing={composing?.hunk === hunk.id ? composing : null}
                onCompose={archived ? undefined : (line, side) => startComment({ hunk: hunk.id, line, side })}
                onFocus={() => jumpToHunk(index)}
                onAccept={isUncommitted || archived ? undefined : () => toggleAccepted(index)}
                draft={draftText.current}
                onDraft={(text) => {
                  draftText.current = text;
                }}
                onSave={saveComment}
                onCancel={stopComment}
                actions={actions}
              />
            ))}
          </ol>
        )}

        {(hidden > 0 || (showAll && hunks.length > 1)) && (
          <p className="stack-more">
            <button type="button" className="text-button" onClick={toggleShowAll}>
              {showAll ? "Focus on the current hunk" : `Show ${plural(hidden, "hidden hunk")}`} <KeyHint action="show-all" />
            </button>
          </p>
        )}

        {fileChanges.length > 0 && <FileChanges changes={fileChanges} onAccept={isUncommitted || archived ? undefined : (change) => saveAccepted(change, fileName(change.file))} />}

        {(next || nextIsUncommitted) && (
          <Link
            className="next-subtask"
            to="/p/$projectId/s/$sessionId"
            params={{ projectId, sessionId: session.id }}
            search={{ commit: next ? next.id : UNCOMMITTED }}
            resetScroll={false}
            viewTransition={false}
          >
            <span className="muted">Next</span>
            {next && (
              <Fraction value={position + 2} total={oldestFirst.length} spoken={`subtask ${position + 2} of ${oldestFirst.length}:`} />
            )}
            <span className="next-subject">{next ? next.subject : "Uncommitted changes"}</span>
            <KeyHint action="commit-next" />
          </Link>
        )}
        {commit && !next && !nextIsUncommitted && hasChanges && (
          <p className="muted stack-end">
            That was the last subtask.{" "}
            <Link to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId: session.id }}>
              Back to the overview
            </Link>
          </p>
        )}

        <SubmitDialog draft={session.draft} overall={overall} setOverall={setOverall} open={submitOpen} onClose={() => setSubmitOpen(false)} actions={actions} onSubmitted={leaveOnSubmit} />
      </section>
    </>
  );
}
