import { Link, useNavigate, useRouter } from "@tanstack/react-router";
import { ReactNode, useEffect, useRef, useState } from "react";
import { changesOf, heldNote, toAccept, useAcceptChanges } from "./accept";
import { useSessionActivity } from "./Activity";
import { toast } from "./Announcer";
import { applySession, SessionDetail, SessionOverview, UNCOMMITTED } from "./api";
import { failureText, SubmitDialog, useCommentActions } from "./Comments";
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
  const [error, setError] = useState("");
  const button = useRef<HTMLButtonElement>(null);

  const { apply } = overview;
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

    const commits = plural(apply.commits, "commit");
    if (!confirming) {
      return {
        sentence: (
          <p>
            Copies {commits} onto {apply.branch}. Nothing has reached {apply.branch} yet
          </p>
        ),
        action: { label: `Apply to ${apply.branch}`, run: () => setConfirming(true) },
      };
    }
    return {
      sentence: (
        <p>
          Copy {commits} onto {apply.branch}?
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
    setError("");
    try {
      await applySession(projectId, session.id);
      await router.invalidate();
      toast(`Applied to ${apply.branch}`);
      focusOverview();
    } catch (failure) {
      setError(failureText(failure));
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
      {error && !apply.applied && <ApplyError message={error} />}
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
