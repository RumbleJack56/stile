import { ReactNode, RefObject } from "react";
import { Hunk, SessionDetail } from "./api";
import { AcceptedMark, Commits, SizeCounts } from "./Commits";
import { capitalize, fileName, rangeLabel } from "./diffLines";
import { Icon } from "./Icons";
import { KeyHint } from "./KeyHint";
import { EarlierRounds } from "./Rounds";
import { SidePanel, useShell } from "./Shell";

export type HunkRow = { hunk: Hunk; index: number; comments: number; missingWhy: boolean };

function PanelSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <details className="panel-section" open>
      <summary>
        <span>{title}</span>
        <Icon name="down" size={14} />
      </summary>
      {children}
    </details>
  );
}

function splitPath(file: string): { dir: string; name: string } {
  const name = fileName(file);
  return { dir: file.slice(0, file.length - name.length), name };
}

export function Navigator({
  projectId,
  session,
  rows,
  currentHunk,
  commitsNav,
  onJump,
}: {
  projectId: string;
  session: SessionDetail;
  rows: HunkRow[];
  currentHunk: number | null;
  commitsNav: RefObject<HTMLElement | null>;
  onJump: (index: number) => void;
}) {
  const { narrow, drawer, closeDrawer } = useShell();
  const current = currentHunk;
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

      <PanelSection title="Subtasks">
        <Commits projectId={projectId} session={session} nav={commitsNav} />
      </PanelSection>

      <PanelSection title="Hunks">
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
                          <span className="hunk-link-range">{capitalize(rangeLabel(row.hunk))}</span>
                          <span className="hunk-link-flags">
                            {row.hunk.accepted && <AcceptedMark />}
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

      {session.reviews.length > 1 && (
        <PanelSection title="Earlier reviews">
          <EarlierRounds reviews={session.reviews.slice(0, -1)} />
        </PanelSection>
      )}
      <p className="panel-keys muted">
        <KeyHint action="hunk-previous" />
        <KeyHint action="hunk-next" /> hunk <KeyHint action="commit-previous" />
        <KeyHint action="commit-next" /> subtask <KeyHint action="shortcuts" /> all keys
      </p>
    </SidePanel>
  );
}
