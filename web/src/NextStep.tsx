import { Link, useNavigate, useRouter } from "@tanstack/react-router";
import { ReactNode, useEffect, useRef, useState } from "react";
import { changesOf, heldNote, toAccept, useAcceptChanges } from "./accept";
import { useSessionActivity } from "./Activity";
import { toast } from "./Announcer";
import { ApplyConflict, applySession, Commit, SessionDetail, SessionOverview, UNCOMMITTED } from "./api";
import { SubmitDialog, useCommentActions } from "./Comments";
import { copyToClipboard } from "./CopyButton";
import { plural } from "./diffLines";
import { Icon } from "./Icons";
import { KeyHint } from "./KeyHint";
import { useShortcuts } from "./keys";
import { usePaletteItems } from "./palette";
import { focusOverview, overviewTitle } from "./Page";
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
const COMMITS_SHOWN = 3;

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
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<Error>();
  const button = useRef<HTMLButtonElement>(null);

  const { apply } = overview;
  const { prediction } = apply;
  const conflicts = apply.ready && prediction?.conflicted ? prediction.conflicts : undefined;
  const oldestFirst = [...overview.commits].reverse();
  const changes = oldestFirst.flatMap(changesOf);
  const accepted = changes.filter((change) => change.accepted).length;
  const waiting = oldestFirst.map((commit) => ({ commit: commit.id, ...toAccept(commit, session) }));
  const free = waiting.reduce((sum, commit) => sum + commit.free.length, 0);
  const held = waiting.reduce((sum, commit) => sum + commit.held, 0);
  const toSession = { to: "/p/$projectId/s/$sessionId", params: { projectId, sessionId: session.id } } as const;

  const tip = oldestFirst.at(-1)?.id;
  useEffect(() => setConfirming(false), [tip, apply.ready, apply.branch]);

  const step = decide();
  const action = step?.action;
  useShortcuts(action ? [{ id: "next-step", run: action.run }] : []);
  usePaletteItems(action ? [{ id: "act-next-step", group: "Actions", label: action.label, keys: "Enter", run: action.run }] : []);

  function decide(): Step | null {
    if (apply.applied) {
      return {
        sentence: (
          <p className="status-done">
            <Icon name="check" size={18} /> Applied to <code>{apply.applied.branch}</code>, {plural(apply.applied.commits.length, "commit")}, <Time iso={apply.applied.at} />
          </p>
        ),
        extra: (
          <Link {...toSession} search={{ commit: oldestFirst[0]?.id }}>
            Read it again
          </Link>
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
    const fresh = answered ? commitsSince(oldestFirst, answered.tip, session.base_commit) : [];
    const firstNew = nextUnaccepted(fresh);
    if (answered && firstNew) {
      return {
        sentence: (
          <p>
            Review {answered.number} answered: {plural(fresh.length, "new subtask")}
          </p>
        ),
        action: { label: "Review what is new", run: read(firstNew) },
      };
    }

    const next = nextUnaccepted(oldestFirst);
    if (next) return { progress: true, action: { label: accepted > 0 ? "Continue review" : "Start review", run: read(next) } };

    if (!apply.ready) return { sentence: <Blockers blockers={apply.blockers} />, hidesBlockers: true };

    const there = prediction?.already_on_branch ?? 0;
    if (there === apply.commits) {
      return {
        sentence: (
          <p>
            {there === 1 ? "The commit is" : `All ${there} commits are`} already on {apply.branch}
          </p>
        ),
      };
    }
    const commits = plural(apply.commits - there, "commit");
    if (!confirming) {
      return conflicts
        ? {
            sentence: (
              <p className="status-warn">
                {conflicts.length > 0 ? `${plural(conflicts.length, "file")} ${conflicts.length === 1 ? "conflicts" : "conflict"}` : "This session conflicts"} with {apply.branch}, so Apply may stop
              </p>
            ),
            extra: (
              <button type="button" className="secondary" ref={button} onClick={() => setConfirming(true)}>
                Apply anyway
              </button>
            ),
          }
        : {
            sentence: (
              <p>
                Copies {commits} onto {apply.branch}
                {there > 0 ? `, ${there} ${there === 1 ? "is" : "are"} already there` : prediction && " cleanly"}. Nothing has reached {apply.branch} yet
              </p>
            ),
            action: { label: `Apply to ${apply.branch}`, run: () => setConfirming(true) },
          };
    }
    return {
      sentence: (
        <p className={conflicts && "status-warn"}>
          {conflicts ? "Apply may stop: copy" : "Copy"} {commits} onto {apply.branch}?
        </p>
      ),
      extra: (
        <>
          <p className="muted">
            Oldest first, with <code>git cherry-pick -x</code>.{apply.moved && ` ${apply.branch} has new commits since this session started; these go on top.`}
          </p>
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

  async function runApply() {
    setBusy(true);
    setFailure(undefined);
    try {
      await applySession(projectId, session.id);
      await router.invalidate();
      toast(`Applied to ${apply.branch}`);
      focusOverview();
    } catch (caught) {
      setFailure(caught as Error);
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

  return (
    <div className="next-step">
      {step.sentence && <div className="next-sentence">{step.sentence}</div>}
      {conflicts && conflicts.length > 0 && <Conflicts conflicts={conflicts} branch={apply.branch} projectId={projectId} sessionId={session.id} />}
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
      {failure && !apply.applied && (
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
