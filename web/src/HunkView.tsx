import { Fragment, useEffect, useId, useMemo, useRef } from "react";
import { Hunk, Side } from "./api";
import { CommentActions, CommentBlock, Composer, Placed } from "./Comments";
import { anchorOf, rangeLabel, sitsOn } from "./diffLines";
import { deriveSteps, rowInStep } from "./steps";

export type Composing = { hunk: string; line: number; side: Side };

export function HunkView({
  hunk,
  stepping,
  missingWhy,
  placed,
  composing,
  onCompose,
  draft,
  onDraft,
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
  draft: string;
  onDraft: (text: string) => void;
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
    <div className={`hunk${stepping === undefined ? "" : " stepping"}`} id={`hunk-${hunk.id}`}>
      <p className="hunk-head" id={headingId}>
        <span className="hunk-range">{label.charAt(0).toUpperCase() + label.slice(1)}</span>
        <span className="add-text">+{hunk.added}</span>
        <span className="remove-text">−{hunk.removed}</span>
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
          {composing?.line === 0 && <Composer label={`Comment on ${hunk.file}, ${label}`} draft={draft} onDraft={onDraft} onSave={onSave} onCancel={onCancel} />}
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
                          {composingHere && <Composer label={`Comment on line ${anchor.line} of ${hunk.file}`} draft={draft} onDraft={onDraft} onSave={onSave} onCancel={onCancel} />}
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
