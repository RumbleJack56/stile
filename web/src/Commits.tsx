import { Link, useNavigate, useRouter } from "@tanstack/react-router";
import { Fragment, RefObject } from "react";
import { SessionDetail, UNCOMMITTED } from "./api";
import { announce } from "./Announcer";
import { plural } from "./diffLines";
import { Icon } from "./Icons";
import { Shortcut, useShortcuts } from "./keys";
import { ActionId, useBindings } from "./keymap";
import { usePaletteItems } from "./palette";
import { commitIn } from "./steps";
import { commitsSince } from "./subtasks";

export function SizeCounts({ added, removed }: { added: number; removed: number }) {
  if (added === 0 && removed === 0) return null;
  return (
    <span className="size">
      {added > 0 && <span className="add-text">+{added}</span>} {removed > 0 && <span className="remove-text">−{removed}</span>}
    </span>
  );
}

export function CommentCount({ count }: { count: number }) {
  return (
    <span className="comment-count" title={plural(count, "comment")}>
      <Icon name="message" size={13} />
      <span aria-hidden="true">{count}</span>
      <span className="sr-only">{plural(count, "comment")}</span>
    </span>
  );
}

export function AcceptedMark() {
  return (
    <span className="status-done" title="Accepted">
      <Icon name="check" size={13} />
      <span className="sr-only">accepted</span>
    </span>
  );
}

function skipToDiff(event: React.MouseEvent) {
  event.preventDefault();
  document.getElementById("diff")?.focus();
}

export function showsUncommitted({ uncommitted, selected }: SessionDetail): boolean {
  return (!uncommitted.error && uncommitted.files > 0) || selected === UNCOMMITTED;
}

export function useCommitMoves(projectId: string, session: SessionDetail, nav: RefObject<HTMLElement | null>, held: (id: ActionId, run: () => void) => Shortcut) {
  const { uncommitted, commits, selected } = session;
  const navigate = useNavigate();
  const router = useRouter();
  const binding = useBindings();
  const oldestFirst = [...commits.map((commit) => commit.id).reverse(), ...(showsUncommitted(session) ? [UNCOMMITTED] : [])];

  function selectCommit(commit: string) {
    return navigate({ to: "/p/$projectId/s/$sessionId", params: { projectId, sessionId: session.id }, search: { commit }, resetScroll: false, viewTransition: false });
  }

  function requestedPosition(): number {
    const commit = commitIn(router.state.location);
    return oldestFirst.indexOf(commit && oldestFirst.includes(commit) ? commit : selected);
  }

  async function showAt(next: number, direction: 1 | -1) {
    if (next < 0 || next >= oldestFirst.length || next === requestedPosition()) {
      announce(direction > 0 ? "Already at the latest changes" : "Already at the oldest commit");
      return;
    }
    const target = oldestFirst[next];
    const focusInList = nav.current?.contains(document.activeElement) ?? false;
    await selectCommit(target);
    requestAnimationFrame(() => {
      const element = focusInList ? document.querySelector<HTMLElement>(".commits a[aria-current]") : document.getElementById("review-title");
      element?.focus({ preventScroll: true });
    });
    const subject = target === UNCOMMITTED ? "Uncommitted changes" : `Commit ${target.slice(0, 7)}: ${commits.find((commit) => commit.id === target)?.subject}`;
    announce(`${subject}, ${next + 1} of ${oldestFirst.length}`);
  }

  useShortcuts([
    held("commit-previous", () => showAt(requestedPosition() - 1, -1)),
    held("commit-next", () => showAt(requestedPosition() + 1, 1)),
    { id: "commit-first", run: () => showAt(0, -1) },
    { id: "commit-last", run: () => showAt(oldestFirst.length - 1, 1) },
    ...(uncommitted.error ? [] : [{ id: "go-uncommitted" as const, run: () => selectCommit(UNCOMMITTED) }]),
  ]);

  usePaletteItems([
    ...(uncommitted.error
      ? []
      : [
          {
            id: "commit-uncommitted",
            group: "Commits" as const,
            label: "Uncommitted changes",
            detail: uncommitted.files === 0 ? "nothing yet" : plural(uncommitted.files, "file"),
            keys: binding("go-uncommitted"),
            icon: "commit" as const,
            run: () => selectCommit(UNCOMMITTED),
          },
        ]),
    ...commits.map((commit) => ({
      id: `commit-${commit.id}`,
      group: "Commits" as const,
      label: commit.subject,
      detail: commit.id.slice(0, 7),
      icon: "commit" as const,
      run: () => selectCommit(commit.id),
    })),
  ]);
}

export function Commits({ projectId, session, nav }: { projectId: string; session: SessionDetail; nav: RefObject<HTMLElement | null> }) {
  const { uncommitted, commits, selected } = session;
  const uncommittedClass = `commit ${uncommitted.large ? "large" : "normal"}${uncommitted.files === 0 ? " idle" : ""}`;
  const showUncommitted = showsUncommitted(session);
  const oldestFirst = [...commits].reverse();
  const review = session.reviews.at(-1);
  const firstNew = review && commitsSince(oldestFirst, review.tip, session.base_commit)[0];

  return (
    <nav className="commits" aria-label="Commits" ref={nav}>
      <a className="skip-inline" href="#diff" onClick={skipToDiff}>
        Skip to the diff
      </a>
      <ol>
        {oldestFirst.map((commit) => (
          <Fragment key={commit.id}>
            {review && commit === firstNew && <li className="new-since">New since review {review.number}</li>}
            <li>
              <Link
                to="/p/$projectId/s/$sessionId"
                params={{ projectId, sessionId: session.id }}
                search={{ commit: commit.id }}
                resetScroll={false}
                viewTransition={false}
                className={`commit ${commit.large ? "large" : "normal"}`}
                title={`${commit.id.slice(0, 7)} · ${commit.subject}`}
                aria-current={selected === commit.id ? "true" : undefined}
              >
                <span className="commit-subject">{commit.subject}</span>
                <span className="commit-figures">
                  {commit.applied ? "applied" : commit.left === 0 && <AcceptedMark />}
                  <SizeCounts added={commit.added} removed={commit.removed} />
                </span>
                {(commit.merge || commit.large) && (
                  <span className="commit-meta">
                    {commit.merge && <span className="tag">merge</span>}
                    {commit.large && <span className="tag large-tag">large</span>}
                  </span>
                )}
              </Link>
            </li>
          </Fragment>
        ))}
        {(uncommitted.error || showUncommitted) && (
          <li>
            {uncommitted.error ? (
              <div className="commit unavailable">
                <span className="commit-subject">Uncommitted changes</span>
                <span className="commit-meta">Unavailable: {uncommitted.error}</span>
              </div>
            ) : (
              <Link
                to="/p/$projectId/s/$sessionId"
                params={{ projectId, sessionId: session.id }}
                search={{ commit: UNCOMMITTED }}
                resetScroll={false}
                viewTransition={false}
                className={uncommittedClass}
                aria-current={selected === UNCOMMITTED ? "true" : undefined}
              >
                <span className="commit-subject">Uncommitted changes</span>
                <span className="commit-figures">
                  {uncommitted.files === 0 ? "nothing yet" : plural(uncommitted.files, "file")}
                  <SizeCounts added={uncommitted.added} removed={uncommitted.removed} />
                </span>
                {uncommitted.large && (
                  <span className="commit-meta">
                    <span className="tag large-tag">large</span>
                  </span>
                )}
              </Link>
            )}
          </li>
        )}
      </ol>
    </nav>
  );
}
