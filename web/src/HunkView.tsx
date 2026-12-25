import { Fragment, ReactNode, useEffect, useId, useMemo, useRef } from "react";
import { Hunk, Side } from "./api";
import { CommentActions, CommentBlock, Composer, Composing, Placed } from "./Comments";
import { AcceptedMark, CommentCount, SizeCounts } from "./Commits";
import { anchorOf, capitalize, rangeLabel, sitsOn } from "./diffLines";
import { deriveSteps, rowInStep } from "./steps";
import { Fraction } from "./Fraction";
import { Icon } from "./Icons";

export type HunkFocus = "current" | "near" | "open";

export function FilePath({ file }: { file: string }) {
  const cut = file.lastIndexOf("/") + 1;
  return (
    <code className="hunk-file-path" title={file}>
      <span className="file-dir">{file.slice(0, cut)}</span>
      {file.slice(cut)}
    </code>
  );
}

export function AcceptButton({ what, accepted, onAccept }: { what: string; accepted: boolean; onAccept: () => void }) {
  return (
    <button
      type="button"
      className={`secondary small hunk-accept${accepted ? " is-accepted" : ""}`}
      aria-pressed={accepted}
      onClick={onAccept}
      title={accepted ? "Accepted. Press to take it back" : `Accept this ${what}`}
    >
      {accepted && <Icon name="check" size={13} />}
      {accepted ? "Accepted" : "Accept"}
    </button>
  );
}

export function HunkView({
  hunk,
  index,
  total,
  focus,
  stepping,
  stepCount,
  missingWhy,
  modeSwitch,
  placed,
  composing,
  onCompose,
  onFocus,
  onAccept,
  draft,
  onDraft,
  onSave,
  onCancel,
  actions,
}: {
  hunk: Hunk;
  index: number;
  total: number;
  focus: HunkFocus;
  stepping?: number;
  stepCount: number;
  missingWhy: boolean;
  modeSwitch?: ReactNode;
  placed: Placed[];
  composing: Composing | null;
  onCompose?: (line: number, side: Side) => void;
  onFocus: () => void;
  onAccept?: () => void;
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
  const near = focus === "near";
  const headingIsShown = !near && hunk.lines.some((line) => line.text.trim() === hunk.heading);

  useEffect(() => {
    const row = table.current?.querySelector("tr.current");
    if (!row) return;
    const { top, bottom } = row.getBoundingClientRect();
    if (top < 96 || bottom > window.innerHeight - 96) row.scrollIntoView({ block: "center" });
  }, [stepping]);

  const heading = (
    <>
      <Fraction value={index + 1} total={total} spoken={`Hunk ${index + 1} of ${total}:`} />
      <FilePath file={hunk.file} />
      <span className="hunk-range">{capitalize(label)}</span>
      {hunk.heading && !headingIsShown && (
        <code className="hunk-heading" title={hunk.heading}>
          {hunk.heading}
        </code>
      )}
    </>
  );

  return (
    <li className={`hunk ${focus}${hunk.accepted ? " accepted" : ""}`} id={`hunk-${hunk.id}`} data-hunk={index} aria-current={focus === "current" ? "step" : undefined}>
      {hunk.why ? (
        <div className="hunk-why">
          <p>
            <span className="why-label">Why</span> {hunk.why}
          </p>
          {hunk.alt_rejected && !near && (
            <p className="muted">
              <span className="why-label">Rejected</span> {hunk.alt_rejected}
            </p>
          )}
        </div>
      ) : (
        missingWhy && <p className="hunk-why missing">The agent gave no reason for this hunk.</p>
      )}
      <div className="hunk-card">
        <div className="hunk-head" id={headingId}>
          {near ? (
            <button type="button" className="hunk-open" onClick={onFocus} title="Review this hunk">
              {heading}
            </button>
          ) : (
            <p className="hunk-title">{heading}</p>
          )}
          {stepping !== undefined && (
            <span className="hunk-step">
              change {stepping}/{stepCount}
            </span>
          )}
          {near && placed.length > 0 && <CommentCount count={placed.length} />}
          {near && hunk.accepted && <AcceptedMark />}
          {hunk.changed_by_update && <span className="status-warn hunk-changed">changed by update</span>}
          <span className="hunk-size" title={`Hunk id ${hunk.id}`}>
            <SizeCounts added={hunk.added} removed={hunk.removed} />
          </span>
          {!near && (
            <div className="hunk-tools">
              {modeSwitch}
              {onAccept && <AcceptButton what="hunk" accepted={hunk.accepted} onAccept={onAccept} />}
              {onCompose && (
                <button type="button" className="secondary small hunk-comment" onClick={() => onCompose(0, "")} aria-label={`Comment on ${hunk.file}, ${label}`}>
                  Comment
                </button>
              )}
            </div>
          )}
        </div>
        {!near && (onHunk.length > 0 || composing?.line === 0) && (
          <div className="comments">
            {onHunk.map((item) => (
              <CommentBlock key={item.comment.id} placed={item} actions={actions} />
            ))}
            {composing?.line === 0 && <Composer label={`Comment on ${hunk.file}, ${label}`} draft={draft} onDraft={onDraft} onSave={onSave} onCancel={onCancel} />}
          </div>
        )}
        {!near && (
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
              const commentOnLine = onCompose && (() => onCompose(anchor.line, anchor.side));
              const hint = onCompose && "Comment on this line";
              return (
                <Fragment key={index}>
                  <tr className={`${row.kind}${row.current ? " current" : ""}`}>
                    <td className={onOldSide && onCompose ? "num commentable" : "num"} onClick={onOldSide ? commentOnLine : undefined} title={onOldSide ? hint : undefined}>
                      {line.old}
                    </td>
                    <td className={onOldSide || !onCompose ? "num" : "num commentable"} onClick={onOldSide ? undefined : commentOnLine} title={onOldSide ? undefined : hint}>
                      {line.new}
                    </td>
                    <td className={onCompose ? "mark commentable" : "mark"} onClick={commentOnLine} title={hint}>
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
        )}
      </div>
    </li>
  );
}
