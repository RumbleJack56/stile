import { ReactNode, RefObject, useEffect, useState } from "react";
import { Hunk, SessionDetail } from "./api";
import { Commits, CommitMoves, SizeCounts } from "./Commits";
import { ReviewsList } from "./Comments";
import { Icon } from "./Icons";
import { KeyHint } from "./KeyHint";
import { ActionId, useBindings } from "./keymap";
import { currentIndex } from "./reading";
import { SidePanel, useShell } from "./Shell";

export type HunkRow = { hunk: Hunk; index: number; comments: number; missingWhy: boolean };

export type Stepping = { hunk: number; step: number; steps: number };

function useCurrentHunk(count: number, selected: string): number {
  const [current, setCurrent] = useState(-1);
  useEffect(() => {
    let frame = 0;
    function update() {
      frame = 0;
      setCurrent(currentIndex([...document.querySelectorAll(".hunk")]));
    }
    function schedule() {
      if (!frame) frame = requestAnimationFrame(update);
    }
    update();
    window.addEventListener("scroll", schedule, { passive: true });
    window.addEventListener("resize", schedule);
    document.addEventListener("focusin", schedule);
    return () => {
      cancelAnimationFrame(frame);
      window.removeEventListener("scroll", schedule);
      window.removeEventListener("resize", schedule);
      document.removeEventListener("focusin", schedule);
    };
  }, [count, selected]);
  return current;
}

function PanelSection({ title, count, children, open = true }: { title: string; count?: number; children: ReactNode; open?: boolean }) {
  return (
    <details className="panel-section" open={open}>
      <summary>
        <span>{title}</span>
        {count !== undefined && <span className="count">{count}</span>}
        <Icon name="down" size={14} />
      </summary>
      {children}
    </details>
  );
}

function Move({
  label,
  status,
  previous,
  next,
}: {
  label: string;
  status: string;
  previous: { name: string; action: ActionId; run: () => void; disabled?: boolean };
  next: { name: string; action: ActionId; run: () => void; disabled?: boolean };
}) {
  const binding = useBindings();
  return (
    <div className="move">
      <p className="move-text">
        <span className="move-label">{label}</span>
        <span className="muted move-status">{status}</span>
      </p>
      <div className="move-buttons">
        <button type="button" className="secondary move-button" onClick={previous.run} disabled={previous.disabled} aria-label={previous.name} aria-keyshortcuts={binding(previous.action)}>
          <Icon name="left" size={16} />
          <KeyHint action={previous.action} />
        </button>
        <button type="button" className="secondary move-button" onClick={next.run} disabled={next.disabled} aria-label={next.name} aria-keyshortcuts={binding(next.action)}>
          <KeyHint action={next.action} />
          <Icon name="right" size={16} />
        </button>
      </div>
    </div>
  );
}

function splitPath(file: string): { dir: string; name: string } {
  const cut = file.lastIndexOf("/");
  return cut === -1 ? { dir: "", name: file } : { dir: file.slice(0, cut + 1), name: file.slice(cut + 1) };
}

function rangeText(hunk: Hunk): string {
  const [label, start, count] = hunk.new_count > 0 ? ["Line", hunk.new_start, hunk.new_count] : ["Removed line", hunk.old_start, hunk.old_count];
  return count === 1 ? `${label} ${start}` : `${label}s ${start}–${start + count - 1}`;
}

export function Navigator({
  projectId,
  session,
  scope,
  updatedAt,
  rows,
  stepping,
  busy,
  commitMoves,
  commitsNav,
  onHunk,
  onJump,
  onStart,
  onStep,
  onLeave,
  onRefresh,
}: {
  projectId: string;
  session: SessionDetail;
  scope: string;
  updatedAt: Date;
  rows: HunkRow[];
  stepping: Stepping | null;
  busy: boolean;
  commitMoves: CommitMoves;
  commitsNav: RefObject<HTMLElement | null>;
  onHunk: (direction: 1 | -1) => void;
  onJump: (index: number) => void;
  onStart: () => void;
  onStep: (direction: 1 | -1) => void;
  onLeave: () => void;
  onRefresh: () => void;
}) {
  const { narrow, drawer, closeDrawer } = useShell();
  const binding = useBindings();
  const seen = useCurrentHunk(rows.length, session.selected);
  const current = stepping ? stepping.hunk : Math.min(seen, rows.length - 1);
  const files = new Set(rows.map((row) => row.hunk.file)).size;
  const grouped: { file: string; rows: HunkRow[] }[] = [];
  for (const row of rows) {
    const last = grouped.at(-1);
    if (last && last.file === row.hunk.file) last.rows.push(row);
    else grouped.push({ file: row.hunk.file, rows: [row] });
  }

  function jump(index: number) {
    if (drawer) closeDrawer(false);
    onJump(index);
  }

  return (
    <SidePanel>
      <div className="panel-top">
        <div>
          <h2 className="panel-title">{scope}</h2>
          <p className="muted panel-sub">
            {rows.length} {rows.length === 1 ? "hunk" : "hunks"} in {files} {files === 1 ? "file" : "files"}
          </p>
        </div>
        {narrow && (
          <button type="button" className="icon-button" onClick={() => closeDrawer()}>
            <Icon name="x" />
            <span className="sr-only">Close the review navigator</span>
          </button>
        )}
      </div>

      <div className="moves" role="group" aria-label="Move through the review">
        <Move
          label="Hunk"
          status={rows.length === 0 ? "none" : current < 0 ? `${rows.length} in this view` : `${current + 1} of ${rows.length}`}
          previous={{ name: "Previous hunk", action: "hunk-previous", run: () => onHunk(-1), disabled: rows.length === 0 }}
          next={{ name: "Next hunk", action: "hunk-next", run: () => onHunk(1), disabled: rows.length === 0 }}
        />
        <Move
          label="Commit"
          status={commitMoves.position < 0 ? "none" : `${commitMoves.position + 1} of ${commitMoves.total}`}
          previous={{ name: "Older commit", action: "commit-previous", run: commitMoves.older, disabled: commitMoves.position <= 0 }}
          next={{ name: "Newer commit", action: "commit-next", run: commitMoves.newer, disabled: commitMoves.position < 0 || commitMoves.position >= commitMoves.total - 1 }}
        />
        {stepping ? (
          <div className="move-step">
            <div className="move">
              <p className="move-text">
                <span className="move-label">Stepping</span>
                <span className="muted move-status">
                  {stepping.step} of {stepping.steps}
                </span>
              </p>
              <div className="move-buttons">
                <button type="button" className="secondary move-button" onClick={() => onStep(-1)} aria-label="Previous step" aria-keyshortcuts={binding("hunk-previous")}>
                  <Icon name="left" size={16} />
                  <KeyHint action="hunk-previous" />
                </button>
                <button type="button" className="secondary move-button" onClick={() => onStep(1)} aria-label="Next step" aria-keyshortcuts={binding("hunk-next")}>
                  <KeyHint action="hunk-next" />
                  <Icon name="right" size={16} />
                </button>
              </div>
            </div>
            <button type="button" className="secondary wide" onClick={onLeave}>
              Done stepping <KeyHint action="step-leave" />
            </button>
          </div>
        ) : (
          <button type="button" className="secondary wide" onClick={onStart} disabled={rows.length === 0}>
            <Icon name="steps" size={16} />
            Step through changes
            <KeyHint action="step" />
          </button>
        )}
        <button type="button" className="secondary wide" onClick={onRefresh} disabled={busy}>
          <Icon name="refresh" size={16} />
          {busy ? "Refreshing" : "Refresh changes"}
          <KeyHint action="refresh" />
        </button>
        <p className="muted updated">
          Updated <time dateTime={updatedAt.toISOString()}>{updatedAt.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" })}</time>
        </p>
      </div>

      <PanelSection title="Commits" count={session.commits.length + (session.uncommitted.error ? 0 : 1)}>
        <Commits projectId={projectId} session={session} nav={commitsNav} />
      </PanelSection>

      <PanelSection title="Hunks" count={rows.length}>
        {rows.length === 0 ? (
          <p className="muted panel-empty">No hunks in this view.</p>
        ) : (
          <ul className="hunk-files">
            {grouped.map((group) => {
              const { dir, name } = splitPath(group.file);
              return (
                <li key={`${group.file}:${group.rows[0].index}`}>
                  <p className="hunk-file" title={group.file}>
                    <Icon name="file" size={14} />
                    <span className="hunk-file-name">{name}</span>
                    {dir && <span className="hunk-file-dir">{dir}</span>}
                  </p>
                  <ul className="hunk-links">
                    {group.rows.map((row) => (
                      <li key={row.hunk.id}>
                        <button type="button" className="hunk-link" aria-current={row.index === current ? "location" : undefined} onClick={() => jump(row.index)}>
                          <span className="hunk-link-range">{rangeText(row.hunk)}</span>
                          <span className="hunk-link-flags">
                            {row.missingWhy && <span className="tag warn-tag">no why</span>}
                            {row.comments > 0 && (
                              <span className="comment-count" title={`${row.comments} ${row.comments === 1 ? "comment" : "comments"}`}>
                                <Icon name="message" size={13} />
                                <span className="sr-only">{row.comments} comments, </span>
                                {row.comments}
                              </span>
                            )}
                          </span>
                          <SizeCounts added={row.hunk.added} removed={row.hunk.removed} />
                        </button>
                      </li>
                    ))}
                  </ul>
                </li>
              );
            })}
          </ul>
        )}
      </PanelSection>

      {session.reviews.length > 0 && (
        <PanelSection title="Reviews" count={session.reviews.length}>
          <ReviewsList reviews={session.reviews} />
        </PanelSection>
      )}
    </SidePanel>
  );
}
