import { useRouter } from "@tanstack/react-router";
import { useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { addComment, Comment, deleteComment, Draft, editComment, Hunk, NewComment, ReviewRound, saveOverall, SessionDetail, Side, submitReview } from "./api";
import { announce, toast } from "./Announcer";
import { Time } from "./Time";

export type Placed = { comment: Comment; round: number | null; closed: boolean };

export const isOpen = (placed: Placed) => !placed.closed;

export function placeComments({ commits, draft, reviews }: SessionDetail, selected: string): Map<string, Placed[]> {
  const otherContexts = new Set(commits.filter((commit) => commit.id !== selected).map((commit) => `commit:${commit.id}`));
  const byHunk = new Map<string, Placed[]>();
  function add(placed: Placed) {
    if (otherContexts.has(placed.comment.context)) return;
    const list = byHunk.get(placed.comment.hunk);
    if (list) list.push(placed);
    else byHunk.set(placed.comment.hunk, [placed]);
  }
  for (const review of reviews) {
    for (const comment of review.comments) add({ comment, round: review.number, closed: review.done !== null });
  }
  for (const comment of draft.comments) add({ comment, round: null, closed: false });
  return byHunk;
}

export function failureText(failure: unknown): string {
  return failure instanceof Error ? failure.message : String(failure);
}

export function useCommentActions(projectId: string, sessionId: string) {
  const router = useRouter();

  async function run(action: () => Promise<void>, done: string) {
    await action();
    await router.invalidate();
    announce(done);
  }

  return {
    add: (comment: NewComment) => run(() => addComment(projectId, sessionId, comment), "Comment saved"),
    edit: (commentId: string, text: string) => run(() => editComment(projectId, sessionId, commentId, text), "Comment changed"),
    remove: (commentId: string) => run(() => deleteComment(projectId, sessionId, commentId), "Comment deleted"),
    saveOverall: (text: string) => run(() => saveOverall(projectId, sessionId, text), "Overall note saved"),
    submit: (overall: string) => run(() => submitReview(projectId, sessionId, overall), "Review submitted"),
  };
}

export type CommentActions = ReturnType<typeof useCommentActions>;

export type Composing = { hunk: string; line: number; side: Side };

function carryComment(composing: Composing, before: Hunk[], after: Hunk[]): Composing | null {
  const old = before.find((hunk) => hunk.id === composing.hunk)!;
  const kept = after.find((hunk) => hunk.id === old.id);
  if (kept && (composing.line === 0 || JSON.stringify(kept.lines) === JSON.stringify(old.lines))) return composing;
  const sameFile = after.filter((hunk) => hunk.file === old.file);
  const ordinal = before.filter((hunk) => hunk.file === old.file).indexOf(old);
  const target = kept ?? sameFile[Math.min(ordinal, sameFile.length - 1)];
  return target ? { hunk: target.id, line: 0, side: "" } : null;
}

export function useComposer(actions: CommentActions, { selected, hunks }: SessionDetail, replaced: string | undefined, follow: (before: Hunk[], commented?: string) => void, addToNote: (addition: string) => void) {
  const [composing, setComposing] = useState<Composing | null>(null);
  const draftText = useRef("");
  const opener = useRef<HTMLElement | null>(null);
  const lastView = useRef({ selected, hunks });

  useLayoutEffect(() => {
    const before = lastView.current;
    lastView.current = { selected, hunks };
    const stayed = before.selected === selected || before.selected === replaced;
    const held = stayed ? composing : null;
    const carried = held && carryComment(held, before.hunks, hunks);
    const changed = replaced ? "Commit changed" : "Code changed";
    setComposing(carried);
    if (replaced) follow(stayed ? before.hunks : [], (carried ?? held)?.hunk);
    if (held && !carried && draftText.current.trim()) {
      addToNote(`${before.hunks.find((hunk) => hunk.id === held.hunk)!.file}: ${draftText.current}`);
      toast(`${changed}. Your comment is in the overall note`);
    } else if (carried && carried !== held) {
      toast(`${changed}. Your comment now points at the whole hunk`);
    } else if (replaced) {
      toast(changed);
    }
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

  return { composing, draftText, startComment, stopComment, saveComment };
}

export function Composer({
  label,
  initial = "",
  draft,
  saveLabel = "Save comment",
  onSave,
  onCancel,
  onDraft,
}: {
  label: string;
  initial?: string;
  draft?: string;
  saveLabel?: string;
  onSave: (text: string) => Promise<void>;
  onCancel: () => void;
  onDraft?: (text: string) => void;
}) {
  const fieldId = useId();
  const field = useRef<HTMLTextAreaElement>(null);
  const [text, setText] = useState(draft || initial);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [discarding, setDiscarding] = useState(false);

  useEffect(() => {
    field.current?.setSelectionRange(text.length, text.length);
  }, []);

  function cancel() {
    if (text.trim() !== initial.trim() && !discarding) {
      setDiscarding(true);
      announce("Press Escape again to discard this comment");
      return;
    }
    onCancel();
  }

  async function save() {
    if (text.trim() === "") {
      setError("Write something first.");
      field.current?.focus();
      return;
    }
    setBusy(true);
    setError("");
    try {
      await onSave(text);
    } catch (failure) {
      setError(failureText(failure));
      setBusy(false);
    }
  }

  return (
    <form
      className="composer"
      onSubmit={(event) => {
        event.preventDefault();
        save();
      }}
    >
      <label htmlFor={fieldId}>{label}</label>
      <textarea
        id={fieldId}
        ref={field}
        value={text}
        autoFocus
        onChange={(event) => {
          setText(event.target.value);
          setDiscarding(false);
          onDraft?.(event.target.value);
        }}
        onKeyDown={(event) => {
          if (event.key === "Escape") {
            event.preventDefault();
            cancel();
          } else if (event.key === "Enter" && (event.ctrlKey || event.metaKey)) {
            event.preventDefault();
            save();
          }
        }}
      />
      {error && (
        <p className="alert" role="alert">
          {error}
        </p>
      )}
      <div className="composer-actions">
        <button type="submit" disabled={busy}>
          {busy ? "Saving..." : saveLabel} <kbd>Ctrl+Enter</kbd>
        </button>
        <button type="button" className="secondary" onClick={cancel} disabled={busy}>
          {discarding ? "Discard comment" : "Cancel"} <kbd>Esc</kbd>
        </button>
      </div>
    </form>
  );
}

function whereLabel(comment: Comment): string {
  if (comment.line === 0) return "whole hunk";
  return `${comment.side === "old" ? "old line" : "line"} ${comment.line}`;
}

export function CommentBlock({ placed, actions }: { placed: Placed; actions: CommentActions }) {
  const { comment, round, closed } = placed;
  const [editing, setEditing] = useState(false);
  const [error, setError] = useState("");
  const isDraft = round === null;
  const pending = !isDraft && !closed && !comment.reply;

  if (editing) {
    return (
      <Composer
        label={`Change comment ${comment.id} on ${comment.file}, ${whereLabel(comment)}`}
        initial={comment.text}
        saveLabel="Save changes"
        onSave={async (text) => {
          await actions.edit(comment.id, text);
          setEditing(false);
        }}
        onCancel={() => setEditing(false)}
      />
    );
  }

  return (
    <article className={`comment${isDraft ? " draft" : ""}`} aria-label={`${isDraft ? "Draft comment" : `Comment from review ${round}`} ${comment.id}`}>
      <p className="comment-head">
        <span className={pending ? "tag warn-tag" : "tag"}>{isDraft ? "Draft" : `Review ${round} · ${closed ? "addressed" : comment.reply ? "answered" : "pending"}`}</span>
        <span className="muted">
          {comment.id} · {whereLabel(comment)}
        </span>
      </p>
      <p className="comment-text">{comment.text}</p>
      {comment.reply && (
        <div className={`comment-reply${comment.reply.status === "addressed" ? " addressed" : ""}`}>
          <p className="comment-head">
            <span className={comment.reply.status === "addressed" ? "status-done" : "status-warn"}>{comment.reply.status === "addressed" ? "Agent: addressed" : "Agent: won't do"}</span>
            {comment.reply.commit && (
              <span className="muted">
                in <code>{comment.reply.commit.slice(0, 7)}</code>
              </span>
            )}
          </p>
          <p className="comment-text">{comment.reply.text}</p>
        </div>
      )}
      {error && (
        <p className="alert" role="alert">
          {error}
        </p>
      )}
      {isDraft && (
        <p className="comment-actions">
          <button type="button" className="secondary" onClick={() => setEditing(true)}>
            Edit
          </button>
          <button
            type="button"
            className="secondary"
            onClick={() => {
              setError("");
              actions.remove(comment.id).catch((failure) => setError(failureText(failure)));
            }}
          >
            Delete
          </button>
        </p>
      )}
    </article>
  );
}

function excerpt(text: string): string {
  const flat = text.replace(/\s+/g, " ");
  return flat.length > 90 ? `${flat.slice(0, 90)}…` : flat;
}

export function SubmitDialog({ draft, overall, setOverall, open, onClose, actions, onSubmitted }: { draft: Draft; overall: string; setOverall: (text: string) => void; open: boolean; onClose: () => void; actions: CommentActions; onSubmitted: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const field = useRef<HTMLTextAreaElement>(null);
  const skipSave = useRef(false);
  const titleId = useId();
  const fieldId = useId();
  const saved = useRef(draft.overall);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const empty = draft.comments.length === 0 && overall.trim() === "";

  useLayoutEffect(() => {
    if (!open || dialog.current?.open) return;
    setError("");
    skipSave.current = false;
    dialog.current?.showModal();
    field.current?.focus();
    field.current?.setSelectionRange(overall.length, overall.length);
  }, [open]);

  useLayoutEffect(() => {
    if (overall.trim() === saved.current) setOverall(draft.overall);
    saved.current = draft.overall;
  }, [draft.overall]);

  function handleClose() {
    if (!skipSave.current && overall.trim() !== draft.overall) {
      actions.saveOverall(overall).catch((failure) => announce(`Could not save the overall note: ${failureText(failure)}`));
    }
    onClose();
  }

  async function submit() {
    if (empty || busy) return;
    setBusy(true);
    setError("");
    try {
      await actions.submit(overall);
      skipSave.current = true;
      setOverall("");
      dialog.current?.close();
      onSubmitted();
    } catch (failure) {
      setError(failureText(failure));
    }
    setBusy(false);
  }

  return (
    <dialog ref={dialog} className="submit" aria-labelledby={titleId} onClose={handleClose}>
      <h1 id={titleId}>Submit for revision</h1>
      <p className="muted">
        {draft.comments.length === 0
          ? "You have no comments yet. You can still send an overall note."
          : `${draft.comments.length === 1 ? "1 comment goes" : `${draft.comments.length} comments go`} to the agent. The agent checks every hunk against each one, not only the line it sits on.`}
      </p>
      {draft.comments.length > 0 && (
        <ul className="draft-list">
          {draft.comments.map((comment) => (
            <li key={comment.id}>
              <code>{comment.file}</code>
              <span className="muted"> · {comment.line > 0 ? `${comment.side === "old" ? "old line" : "line"} ${comment.line}` : "whole hunk"}</span>
              <br />
              {excerpt(comment.text)}
            </li>
          ))}
        </ul>
      )}
      <div className="composer">
        <label htmlFor={fieldId}>
          Overall note <span className="muted">(optional)</span>
        </label>
        <textarea
          id={fieldId}
          ref={field}
          value={overall}
          onChange={(event) => setOverall(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Enter" && (event.ctrlKey || event.metaKey)) {
              event.preventDefault();
              submit();
            }
          }}
        />
      </div>
      {error && (
        <p className="alert" role="alert">
          {error}
        </p>
      )}
      <div className="composer-actions">
        <button type="button" onClick={submit} disabled={empty || busy}>
          {busy ? "Submitting..." : "Submit for revision"} <kbd>Ctrl+Enter</kbd>
        </button>
        <button type="button" className="secondary" onClick={() => dialog.current?.close()}>
          Cancel <kbd>Esc</kbd>
        </button>
      </div>
    </dialog>
  );
}

export function ReviewsList({ reviews }: { reviews: ReviewRound[] }) {
  return (
    <ol className="reviews" aria-label="Review rounds">
      {[...reviews].reverse().map((review) => (
        <li key={review.number} className={review.done ? "review-round" : "review-round pending"}>
          <span className="commit-subject">Review {review.number}</span>
          <span className="commit-meta">
            <span className={`tag ${review.done ? "done-tag" : "warn-tag"}`}>{review.done ? "addressed" : "sent, waiting"}</span>
            <span>
              {review.comments.length} {review.comments.length === 1 ? "comment" : "comments"}
            </span>
            <Time iso={review.submitted_at} />
          </span>
          {review.done && <span className="muted round-summary">{review.done.summary}</span>}
        </li>
      ))}
    </ol>
  );
}
