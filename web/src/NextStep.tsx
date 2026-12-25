import { Link, useNavigate, useRouter } from "@tanstack/react-router";
import { ReactNode, useEffect, useRef, useState } from "react";
import { changesOf, heldNote, toAccept, useAcceptChanges } from "./accept";
import { useSessionActivity } from "./Activity";
import { toast } from "./Announcer";
import { ApplyConflict, ApplyPrediction, applySession, archiveSession, ApplyStrategy, cancelUpdate, Commit, SessionDetail, SessionOverview, Sync, UNCOMMITTED } from "./api";
import { BringUp } from "./BringUp";
import { SubmitDialog, useCommentActions } from "./Comments";
import { copyToClipboard } from "./CopyButton";
import { plural } from "./diffLines";
import { Icon } from "./Icons";
import { KeyHint } from "./KeyHint";
import { useShortcuts } from "./keys";
import { usePaletteItems } from "./palette";
import { focusOverview, overviewTitle } from "./Page";
import { applyStrategyKey, usePref } from "./prefs";
import { Switch } from "./Segmented";
import { commitsSince, nextUnaccepted } from "./subtasks";
import { Time } from "./Time";

type Step = {
  sentence?: ReactNode;
  progress?: boolean;
  action?: { label: string; run: () => void };
  extra?: ReactNode;
  hidesBlockers?: boolean;
};

function Blockers({ blockers }: { blockers: string[] }) {
  return (
    <ul className="next-blockers" aria-label="What has to happen first">
      {blockers.map((blocker) => (
        <li key={blocker}>{blocker}</li>
      ))}
    </ul>
  );
}

const CONFLICTS_SHOWN = 5;
const updateRequest = "Run stile status and do what it says.";
const COMMITS_SHOWN = 3;

function applicable(outcome?: ApplyPrediction): boolean {
  return !!outcome && !outcome.conflicted && outcome.commits > 0;
}

function Side({ label, commits, show }: { label: string; commits: Commit[]; show: (commit: Commit) => ReactNode }) {
  if (commits.length === 0) return null;
  return (
    <>
      <dt>{label}</dt>
      {commits.slice(0, COMMITS_SHOWN).map((commit) => (
        <dd key={commit.id}>{show(commit)}</dd>
      ))}
      {commits.length > COMMITS_SHOWN && <dd className="muted">and {commits.length - COMMITS_SHOWN} more</dd>}
    </>
  );
}

function Conflicts({ conflicts, branch, projectId, sessionId }: { conflicts: ApplyConflict[]; branch: string; projectId: string; sessionId: string }) {
  return (
    <ul className="next-conflicts" aria-label="Files that conflict">
      {conflicts.slice(0, CONFLICTS_SHOWN).map((conflict) => (
        <li key={conflict.file}>
          <code>{conflict.file}</code>
          <dl>
            <Side
              label="This session"
              commits={conflict.session}
              show={(commit) => (
                <Link to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId }} search={{ commit: commit.id }}>
                  {commit.subject}
                </Link>
              )}
            />
            <Side label={`On ${branch}`} commits={conflict.branch} show={(commit) => commit.subject} />
          </dl>
        </li>
      ))}
      {conflicts.length > CONFLICTS_SHOWN && <li className="muted">and {conflicts.length - CONFLICTS_SHOWN} more</li>}
    </ul>
  );
}

export function NextStep({ session, overview, projectId }: { session: SessionDetail; overview: SessionOverview; projectId: string }) {
  const navigate = useNavigate();
  const router = useRouter();
  const accept = useAcceptChanges(projectId, session.id);
  const actions = useCommentActions(projectId, session.id);
  const { kind } = useSessionActivity(projectId, session);
  const [submitOpen, setSubmitOpen] = useState(false);
  const [overall, setOverall] = useState(session.draft.overall);
  const [confirming, setConfirming] = useState(false);
  const [archiving, setArchiving] = useState(false);
  const archiveButton = useRef<HTMLButtonElement>(null);
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<Error>();
  const button = useRef<HTMLButtonElement>(null);
  const [preferred, setPreferred] = usePref<ApplyStrategy>(applyStrategyKey, "squash");

  const { apply } = overview;
  const predicted = apply.ready ? apply.prediction : undefined;
  const otherThan = (one: ApplyStrategy): ApplyStrategy => (one === "squash" ? "replay" : "squash");
  const skipped = predicted && !predicted.replay.conflicted ? predicted.replay.skipped : 0;
  const count = predicted && !predicted.replay.conflicted ? predicted.replay.commits : apply.commits;
  let strategy: ApplyStrategy = apply.commits === 1 || (count < 2 && applicable(predicted?.replay)) ? "replay" : preferred;
  const addsNothing = predicted && !predicted[strategy].conflicted && predicted[strategy].commits === 0;
  if (addsNothing && applicable(predicted[otherThan(strategy)])) strategy = otherThan(strategy);
  const outcome = predicted?.[strategy];
  const conflicts = outcome?.conflicted ? outcome.conflicts : undefined;
  const clash = !conflicts && overview.sync?.state === "needed" ? overview.sync : undefined;
  const choosable = count > 1 && (!predicted || (applicable(predicted.squash) && applicable(predicted.replay)));
  const asOne = strategy === "squash" && count > 1 ? " as one commit" : "";
  const oldestFirst = [...overview.commits].reverse();
  const unapplied = oldestFirst.filter((commit) => !commit.applied);
  const last = apply.applied?.at(-1);
  const done = !!last && apply.commits === 0;
  const earlier = oldestFirst.length - unapplied.length;
  const commits = plural(count, earlier > 0 ? "new commit" : "commit");
  const changes = unapplied.flatMap(changesOf);
  const accepted = changes.filter((change) => change.accepted).length;
  const waiting = unapplied.map((commit) => ({ commit: commit.id, ...toAccept(commit, session) }));
  const own = new Set(apply.applied?.flatMap((application) => application.commits));
  const notOwn = (list: ApplyConflict[]) => list.map((conflict) => ({ ...conflict, branch: conflict.branch.filter((commit) => !own.has(commit.id)) }));
  const free = waiting.reduce((sum, commit) => sum + commit.free.length, 0);
  const held = waiting.reduce((sum, commit) => sum + commit.held, 0);
  const toSession = { to: "/p/$projectId/s/$sessionId", params: { projectId, sessionId: session.id } } as const;

  const tip = oldestFirst.at(-1)?.id;
  useEffect(() => {
    setConfirming(false);
    setArchiving(false);
  }, [tip, apply.ready, apply.branch, apply.head]);
  useEffect(() => setFailure(undefined), [apply.applied?.length]);

  const step = decide();
  const action = step?.action;
  useShortcuts(action ? [{ id: "next-step", run: action.run }] : []);
  usePaletteItems(action ? [{ id: "act-next-step", group: "Actions", label: action.label, keys: "Enter", run: action.run }] : []);

  function decide(): Step | null {
    if (overview.sync?.state === "syncing") return waitingForAgent(overview.sync);

    if (done) {
      if (archiving && !session.archived) return confirmArchive();
      const readAgain = tip && (
        <Link {...toSession} search={{ commit: oldestFirst[0]?.id }}>
          Read it again
        </Link>
      );
      return {
        sentence: (
          <p className="status-done">
            <Icon name="check" size={18} /> Applied to <code>{last.branch}</code> as {last.commits.length === 1 ? "one commit" : plural(last.commits.length, "commit")}, <Time iso={last.at} />
            {session.archived && ". Archived."}
          </p>
        ),
        extra: session.archived ? (
          readAgain
        ) : (
          <div className="next-buttons">
            {readAgain}
            <button type="button" className="secondary" ref={archiveButton} onClick={startArchive}>
              Archive
            </button>
          </div>
        ),
        hidesBlockers: true,
      };
    }

    const drafts = session.draft.comments.length;
    if (drafts > 0 || session.draft.overall) {
      return {
        sentence: <p>{drafts > 0 ? `${plural(drafts, "comment")} not sent yet` : "Your overall note is not sent yet"}</p>,
        progress: free > 0,
        action: { label: drafts > 0 ? `Submit for revision (${drafts})` : "Submit for revision", run: () => setSubmitOpen(true) },
      };
    }

    const openReview = session.reviews.find((review) => !review.done);
    if (openReview && (kind === "working" || kind === "stalled")) return { sentence: <p>The agent is working on review {openReview.number}</p> };
    if (openReview) {
      const request = `Address review ${openReview.number}.`;
      return {
        sentence: (
          <p>
            Review {openReview.number} is sent. Tell the agent in its terminal: “{request}”
            <button type="button" className="icon-button small" title="Copy" onClick={() => copyToClipboard(request, true)}>
              <Icon name="copy" size={15} />
              <span className="sr-only">Copy “{request}”</span>
            </button>
          </p>
        ),
      };
    }

    const read = (search: { commit: string; hunk?: number }) => () => navigate({ ...toSession, search });

    if (!tip) {
      if (session.uncommitted.files === 0) return null;
      return { sentence: <p>Nothing is committed yet</p>, action: { label: "Start review", run: read({ commit: UNCOMMITTED }) } };
    }

    const answered = session.reviews.at(-1);
    const since = answered ? commitsSince(oldestFirst, answered.tip, session.base_commit).filter((commit) => !commit.applied) : [];
    const firstNew = nextUnaccepted(since);
    if (answered && firstNew) {
      return {
        sentence: (
          <p>
            Review {answered.number} answered: {plural(since.length, "new subtask")}
          </p>
        ),
        action: { label: "Review what is new", run: read(firstNew) },
      };
    }

    const next = nextUnaccepted(unapplied);
    if (next) return { progress: true, action: { label: accepted > 0 ? "Continue review" : "Start review", run: read(next) } };

    if (!apply.ready) return { sentence: <Blockers blockers={apply.blockers} />, hidesBlockers: true };

    if (outcome && !outcome.conflicted && outcome.commits === 0) {
      return {
        sentence: <p>Nothing left to apply: {apply.branch} already has these changes</p>,
      };
    }

    if (conflicts) {
      const other = otherThan(strategy);
      const at = outcome?.stopped_at && ` at “${outcome.stopped_at.subject}”`;
      return {
        sentence: (
          <p className="status-warn">
            {conflicts.length > 0 ? `${plural(conflicts.length, "file")} ${conflicts.length === 1 ? "conflicts" : "conflict"}` : "This session conflicts"} with {apply.branch}
            {at}, so Apply is not possible yet
          </p>
        ),
        extra: applicable(predicted?.[other]) && (
          <button type="button" className="secondary" onClick={() => setPreferred(other)}>
            Apply as {other === "squash" ? "one commit" : plural(predicted!.replay.commits, "commit")} instead
          </button>
        ),
      };
    }

    if (!confirming) {
      return {
        sentence: (
          <p>
            Copies {commits} onto {apply.branch}
            {asOne}
            {skipped > 0 && ` and skips ${skipped} that ${skipped === 1 ? "changes" : "change"} nothing there`}
            {!last && `. Nothing has reached ${apply.branch} yet`}
          </p>
        ),
        action: { label: `Apply to ${apply.branch}`, run: () => setConfirming(true) },
      };
    }
    return {
      sentence: (
        <p>
          Copy {commits} onto {apply.branch}
          {asOne}?
        </p>
      ),
      extra: (
        <>
          {choosable && (
            <Switch
              label="How to copy"
              value={strategy}
              options={[
                { value: "squash", label: "One commit" },
                { value: "replay", label: commits },
              ]}
              onChange={setPreferred}
            />
          )}
          {apply.commits === 1 && <p className="muted">{unapplied[0]?.subject}</p>}
          {apply.moved && !apply.lacks && (
            <p className="muted">
              {apply.branch} has new commits since {last ? "the last Apply" : "this session started"}.
            </p>
          )}
          {session.sync?.state === "untested" && <p className="status-warn">Not re-tested since the update.</p>}
          <div className="next-buttons">
            <button type="button" onClick={(event) => event.detail < 2 && runApply()} disabled={busy}>
              {busy ? "Applying…" : "Apply"}
            </button>
            <button type="button" className="secondary" onClick={cancelApply} disabled={busy} autoFocus>
              Cancel
            </button>
          </div>
        </>
      ),
    };
  }

  function waitingForAgent({ branch, commit, files = [], stuck, busy: gitWorking }: Sync): Step {
    const atWork = kind === "working" || kind === "stalled";
    return {
      sentence: (
        <p>
          Updating onto {branch}
          {commit && `, stopped at “${commit}”`}
        </p>
      ),
      extra: gitWorking ? (
        <p>git is still working on this update.</p>
      ) : (
        <>
          {stuck ? (
            <p className="status-warn">The update cannot go on from here: cancel, then bring up to date again.</p>
          ) : (
            <>
              <p>{files.length > 0 ? `The agent has to resolve ${plural(files.length, "file")}:` : "No file is left to resolve. The agent has to continue the update."}</p>
              {files.length > 0 && (
                <ul className="next-files">
                  {files.map((file) => (
                    <li key={file}>
                      <code>{file}</code>
                    </li>
                  ))}
                </ul>
              )}
              {!atWork && (
                <p>
                  Tell the agent in its terminal: “{updateRequest}”
                  <button type="button" className="icon-button small" title="Copy" onClick={() => copyToClipboard(updateRequest, true)}>
                    <Icon name="copy" size={15} />
                    <span className="sr-only">Copy “{updateRequest}”</span>
                  </button>
                </p>
              )}
            </>
          )}
          <div className="next-buttons">
            <button type="button" className="secondary" onClick={(event) => event.detail < 2 && runCancelUpdate()} disabled={busy || atWork} aria-describedby={atWork ? "cancel-reason" : undefined}>
              {busy ? "Cancelling…" : "Cancel update"}
            </button>
            {atWork && (
              <p className="muted" id="cancel-reason">
                The agent is at work: wait until it is done, or stop it. If none is running, run <code>stile work done</code> in the worktree.
              </p>
            )}
          </div>
        </>
      ),
      hidesBlockers: true,
    };
  }

  async function runCancelUpdate() {
    setBusy(true);
    setFailure(undefined);
    try {
      await cancelUpdate(projectId, session.id, apply.tip);
      await router.invalidate();
      toast("Update cancelled");
      focusOverview();
    } catch (caught) {
      setFailure(caught as Error);
      await router.invalidate();
    }
    setBusy(false);
  }

  function confirmArchive(): Step {
    const { ignored = [], ignored_count: ignoredCount = 0 } = overview;
    return {
      sentence: <p>Archive this session?</p>,
      extra: (
        <>
          <p>
            Removes the folder <code>{session.worktree}</code> and the branch <code>{session.branch}</code>. The review stays here to read.
          </p>
          {ignoredCount > 0 && (
            <p>
              Also deleted, ignored by git: <code>{ignored.join(", ")}</code>
              {ignoredCount > ignored.length && ` and ${ignoredCount - ignored.length} more`}
            </p>
          )}
          <div className="next-buttons">
            <button type="button" onClick={(event) => event.detail < 2 && runArchive()} disabled={busy}>
              {busy ? "Archiving…" : "Archive"}
            </button>
            <button type="button" className="secondary" onClick={cancelArchive} disabled={busy} autoFocus>
              Cancel
            </button>
          </div>
        </>
      ),
      hidesBlockers: true,
    };
  }

  function startArchive() {
    setArchiving(true);
    router.invalidate();
  }

  async function runArchive() {
    setBusy(true);
    setFailure(undefined);
    try {
      await archiveSession(projectId, session.id, apply.tip);
      await router.invalidate();
      toast("Archived");
      focusOverview();
    } catch (caught) {
      setFailure(caught as Error);
      setArchiving(false);
      await router.invalidate();
    }
    setBusy(false);
  }

  function cancelArchive() {
    setArchiving(false);
    requestAnimationFrame(() => archiveButton.current?.focus());
  }

  async function runApply() {
    setBusy(true);
    setFailure(undefined);
    try {
      await applySession(projectId, session.id, { strategy, tip: apply.tip, branch: apply.branch, head: apply.head });
      await router.invalidate();
      toast(`Applied to ${apply.branch}`);
      focusOverview();
    } catch (caught) {
      setFailure(caught as Error);
      await router.invalidate();
    }
    setBusy(false);
  }

  function cancelApply() {
    setConfirming(false);
    requestAnimationFrame(() => button.current?.focus());
  }

  function acceptEverything() {
    accept(Object.fromEntries(waiting.map(({ commit, free }) => [commit, free])), `Accepted ${plural(free, "change")}${heldNote(held)}`, overviewTitle);
  }

  if (!step) return null;

  const bringUp = overview.behind && (
    <div className="next-buttons">
      <BringUp projectId={projectId} sessionId={session.id} behind={overview.behind} onFailure={setFailure} />
    </div>
  );

  return (
    <div className="next-step">
      {step.sentence && <div className="next-sentence">{step.sentence}</div>}
      {last && !done && apply.lacks && (
        <p className="status-warn">
          {apply.lacks} does not have all the commits Stile applied (last <Time iso={last.at} />), so Apply copies the whole session again
        </p>
      )}
      {last && !done && earlier > 0 && (
        <p className="muted">
          {plural(earlier, "earlier subtask")} applied to {last.branch} <Time iso={last.at} />
        </p>
      )}
      {conflicts && conflicts.length > 0 && (
        <Conflicts conflicts={notOwn(conflicts)} branch={apply.branch} projectId={projectId} sessionId={session.id} />
      )}
      {conflicts && overview.sync?.state === "needed" && bringUp}
      {step.progress && (
        <div className="next-progress">
          <progress max={changes.length} value={accepted} aria-labelledby="next-count" />
          <span id="next-count" className="num">
            {accepted} of {changes.length} accepted
          </span>
        </div>
      )}
      {action && (
        <div className="next-buttons">
          <button type="button" className="next-action" ref={button} onClick={action.run}>
            {action.label} <KeyHint action="next-step" />
          </button>
          {step.progress && free > 0 && (
            <button type="button" className="secondary" onClick={acceptEverything}>
              {held > 0 ? `Accept ${free} without comments` : `Accept all ${plural(free, "change")}`}
            </button>
          )}
        </div>
      )}
      {step.extra}
      {clash && apply.prediction && (
        <>
          <p className="next-clash">
            <Icon name="conflict" size={16} /> Conflicts with {clash.branch}
          </p>
          <Conflicts conflicts={notOwn(apply.prediction.squash.conflicts)} branch={clash.branch} projectId={projectId} sessionId={session.id} />
          {bringUp}
        </>
      )}
      {failure && !session.archived && (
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
      {!step.hidesBlockers && apply.blockers.length > 0 && (
        <details>
          <summary>What Apply still needs</summary>
          <Blockers blockers={apply.blockers} />
        </details>
      )}
      <SubmitDialog draft={session.draft} overall={overall} setOverall={setOverall} open={submitOpen} onClose={() => setSubmitOpen(false)} actions={actions} onSubmitted={focusOverview} />
    </div>
  );
}
