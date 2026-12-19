import { useRouter } from "@tanstack/react-router";
import { useEffect, useId, useRef, useState } from "react";
import { Hunk, SessionDetail } from "./api";
import { announce } from "./Announcer";
import { SizeCounts } from "./Commits";
import { useShortcuts } from "./keys";

const recommendedCommitLines = 250;

function groupByFile(hunks: Hunk[]): { file: string; hunks: Hunk[] }[] {
  const files: { file: string; hunks: Hunk[] }[] = [];
  for (const hunk of hunks) {
    const last = files.at(-1);
    if (last && last.file === hunk.file) {
      last.hunks.push(hunk);
    } else {
      files.push({ file: hunk.file, hunks: [hunk] });
    }
  }
  return files;
}

function plural(count: number, word: string): string {
  return `${count} ${word}${count === 1 ? "" : "s"}`;
}

function rangeLabel(hunk: Hunk): string {
  const [label, start, count] = hunk.new_count > 0 ? ["line", hunk.new_start, hunk.new_count] : ["removed line", hunk.old_start, hunk.old_count];
  return count === 1 ? `${label} ${start}` : `${label}s ${start}–${start + count - 1}`;
}

export function viewLabel(session: SessionDetail): string {
  if (session.selected === "uncommitted") return "Uncommitted changes";
  if (session.commit) return `Commit ${session.commit.id.slice(0, 7)}`;
  return "No commits yet";
}

function useRefresh() {
  const router = useRouter();
  const [busy, setBusy] = useState(false);

  async function refresh() {
    setBusy(true);
    try {
      await router.invalidate();
      announce("Refreshed");
    } finally {
      setBusy(false);
    }
  }

  return { busy, refresh };
}

const scrolledPastPixels = 24;

function indexOfCurrent(elements: Element[]): number {
  const focused = elements.findIndex((element) => element.contains(document.activeElement));
  if (focused !== -1) return focused;
  return elements.reduce((current, element, index) => (element.getBoundingClientRect().top <= scrolledPastPixels ? index : current), -1);
}

function moveTo(selector: string, direction: 1 | -1, noun: string, focusSelector: string) {
  const elements = [...document.querySelectorAll<HTMLElement>(selector)];
  if (elements.length === 0) {
    announce(`No ${noun.toLowerCase()}s to move through`);
    return;
  }
  const position = Math.min(elements.length - 1, Math.max(0, indexOfCurrent(elements) + direction));
  const target = elements[position];
  target.querySelector<HTMLElement>(focusSelector)?.focus({ preventScroll: true });
  target.scrollIntoView({ block: "start" });
  announce(`${noun} ${position + 1} of ${elements.length}`);
}

export function Review({ session }: { session: SessionDetail }) {
  const { commit, hunks, unshown, selected } = session;
  const previousSelected = useRef(selected);
  const section = useRef<HTMLElement>(null);
  const { busy, refresh } = useRefresh();

  useShortcuts([
    { id: "file-previous", group: "Files", label: "Previous file", keys: ["{"], run: () => moveTo(".file", -1, "File", ".file-name") },
    { id: "file-next", group: "Files", label: "Next file", keys: ["}"], run: () => moveTo(".file", 1, "File", ".file-name") },
    { id: "hunk-next", group: "Hunks", label: "Next hunk", keys: ["J"], run: () => moveTo(".hunk", 1, "Hunk", ".diff-scroll") },
    { id: "hunk-previous", group: "Hunks", label: "Previous hunk", keys: ["K"], run: () => moveTo(".hunk", -1, "Hunk", ".diff-scroll") },
    { id: "refresh", group: "Refresh", label: "Refresh the changes", keys: ["R"], run: refresh },
  ]);

  useEffect(() => {
    if (previousSelected.current !== selected) {
      previousSelected.current = selected;
      const top = section.current?.getBoundingClientRect().top ?? 0;
      if (top < 0 || top > window.innerHeight * 0.6) {
        section.current?.scrollIntoView({ block: "start" });
      }
    }
  }, [selected]);

  const isUncommitted = selected === "uncommitted";
  const files = groupByFile(hunks);
  const added = hunks.reduce((sum, hunk) => sum + hunk.added, 0);
  const removed = hunks.reduce((sum, hunk) => sum + hunk.removed, 0);
  const summary = commit ? session.commits.find((candidate) => candidate.id === commit.id) : undefined;
  const changedLines = isUncommitted ? session.uncommitted.added + session.uncommitted.removed : summary ? summary.added + summary.removed : 0;
  const large = isUncommitted ? session.uncommitted.large : (summary?.large ?? false);

  return (
    <section className="review" id="diff" tabIndex={-1} ref={section} aria-labelledby="review-title">
      <div className="review-head">
        <h3 id="review-title" tabIndex={-1}>
          {isUncommitted && "Uncommitted changes"}
          {commit && (
            <>
              <code className="chip" title={commit.id}>
                {commit.id.slice(0, 7)}
              </code>{" "}
              {commit.subject}
            </>
          )}
          {!isUncommitted && !commit && "Nothing to review yet"}
        </h3>
        <button type="button" className="secondary" onClick={refresh} disabled={busy}>
          {busy ? "Refreshing..." : "Refresh"}
        </button>
      </div>

      {!isUncommitted && !commit && (
        <div className="empty">
          <p className="empty-title">No commits yet, and nothing uncommitted</p>
          <p className="muted">When the agent edits files or commits in the worktree, press Refresh to see its changes.</p>
        </div>
      )}

      {isUncommitted && <p className="muted">Changes in the worktree that are not committed yet, including new files. Press Refresh to see newer edits.</p>}
      {commit?.body && <p className="commit-body">{commit.body}</p>}
      {summary?.merge && <p className="muted">A merge commit. It shows what the merge brought into this branch, compared with the branch before the merge.</p>}
      {large && (
        <p className="note">
          {plural(changedLines, "changed line")} is over the recommended {recommendedCommitLines} for one commit. It may be easier to review as smaller commits.
        </p>
      )}

      {(isUncommitted || commit) &&
        (hunks.length > 0 ? (
          <p className="muted summary">
            {plural(hunks.length, "hunk")} in {plural(files.length, "file")} · <SizeCounts added={added} removed={removed} />
          </p>
        ) : (
          <div className="empty">
            <p className="empty-title">{isUncommitted ? "Nothing uncommitted" : "No line changes to show"}</p>
            <p className="muted">{isUncommitted ? "The worktree matches its latest commit." : "This commit changes no lines that can be shown as hunks."}</p>
          </div>
        ))}

      {files.map((file) => (
        <article className="file" key={file.file}>
          <h4 className="file-name" tabIndex={-1}>
            <code>{file.file}</code>
          </h4>
          {file.hunks.map((hunk) => (
            <HunkView key={`${hunk.old_start}:${hunk.new_start}`} hunk={hunk} />
          ))}
        </article>
      ))}

      {unshown.length > 0 && (
        <div className="unshown">
          <h4>Not shown as hunks</h4>
          <ul>
            {unshown.map((item) => (
              <li key={item.file}>
                <code>{item.file}</code> <span className="muted">{item.reason}</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </section>
  );
}

function HunkView({ hunk }: { hunk: Hunk }) {
  const headingId = useId();
  const label = rangeLabel(hunk);

  return (
    <div className="hunk">
      <p className="hunk-head" id={headingId}>
        <span className="hunk-range">{label.charAt(0).toUpperCase() + label.slice(1)}</span>
        <span className="add-text">+{hunk.added}</span>
        <span className="remove-text">−{hunk.removed}</span>
        <span className="muted">{plural(hunk.size, "line")}</span>
        {hunk.oversized && <span className="badge">oversized</span>}
      </p>
      <div className="diff-scroll" role="region" aria-label={`${hunk.file}, ${label}`} tabIndex={0}>
        <table className="diff">
          <tbody>
            {hunk.lines.map((line, index) => (
              <tr className={line.kind} key={index}>
                <td className="num">{line.old}</td>
                <td className="num">{line.new}</td>
                <td className="mark">
                  <span aria-hidden="true">{line.kind === "add" ? "+" : line.kind === "remove" ? "−" : ""}</span>
                  {line.kind !== "context" && <span className="sr-only">{line.kind === "add" ? "added" : "removed"}</span>}
                </td>
                <td className="code">{line.text}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
