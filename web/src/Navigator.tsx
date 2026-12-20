import { ReactNode, RefObject, useEffect, useState } from "react";
import { Hunk, SessionDetail } from "./api";
import { Commits, SizeCounts } from "./Commits";
import { ReviewsList } from "./Comments";
import { Icon } from "./Icons";
import { KeyHint } from "./KeyHint";
import { currentIndex } from "./reading";
import { SidePanel, useShell } from "./Shell";

export type HunkRow = { hunk: Hunk; index: number; comments: number; missingWhy: boolean };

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
  rows,
  steppingHunk,
  commitsNav,
  onJump,
}: {
  projectId: string;
  session: SessionDetail;
  rows: HunkRow[];
  steppingHunk: number | null;
  commitsNav: RefObject<HTMLElement | null>;
  onJump: (index: number) => void;
}) {
  const { narrow, drawer, closeDrawer } = useShell();
  const seen = useCurrentHunk(rows.length, session.selected);
  const current = steppingHunk ?? Math.min(seen, rows.length - 1);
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
      {narrow && (
        <div className="panel-top">
          <button type="button" className="icon-button" onClick={() => closeDrawer()}>
            <Icon name="x" />
            <span className="sr-only">Close the review navigator</span>
          </button>
        </div>
      )}

      <PanelSection title="Commits" count={session.commits.length + (!session.uncommitted.error && (session.uncommitted.files > 0 || session.selected === "uncommitted") ? 1 : 0)}>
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
      <p className="panel-keys muted">
        <KeyHint action="hunk-previous" />
        <KeyHint action="hunk-next" /> hunk <KeyHint action="commit-previous" />
        <KeyHint action="commit-next" /> commit <KeyHint action="shortcuts" /> all keys
      </p>
    </SidePanel>
  );
}
