import { Link, useNavigate, useRouter } from "@tanstack/react-router";
import { RefObject } from "react";
import { SessionDetail, UNCOMMITTED } from "./api";
import { announce } from "./Announcer";
import { useShortcuts } from "./keys";
import { useBindings } from "./keymap";
import { usePaletteItems } from "./palette";
import { commitIn } from "./steps";

export function SizeCounts({ added, removed }: { added: number; removed: number }) {
  return (
    <span className="size">
      <span className="add-text">+{added}</span> <span className="remove-text">−{removed}</span>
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

export function useCommitMoves(projectId: string, session: SessionDetail, nav: RefObject<HTMLElement | null>) {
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
    { id: "commit-previous", run: () => showAt(requestedPosition() - 1, -1) },
    { id: "commit-next", run: () => showAt(requestedPosition() + 1, 1) },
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
            detail: uncommitted.files === 0 ? "nothing yet" : `${uncommitted.files} ${uncommitted.files === 1 ? "file" : "files"}`,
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

  return (
    <nav className="commits" aria-label="Commits" ref={nav}>
      <a className="skip-inline" href="#diff" onClick={skipToDiff}>
        Skip to the diff
      </a>
      <ol>
        <li className="session-start">
          Session start <code title={session.base_commit}>{session.base_commit.slice(0, 7)}</code>
        </li>
        {[...commits].reverse().map((commit) => (
          <li key={commit.id}>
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
              <span className="commit-meta">
                <SizeCounts added={commit.added} removed={commit.removed} />
                {commit.merge && <span className="tag">merge</span>}
                {commit.large && <span className="tag large-tag">large</span>}
              </span>
            </Link>
          </li>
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
                <span className="commit-meta">
                  {uncommitted.files === 0 ? (
                    <span>nothing yet</span>
                  ) : (
                    <>
                      <SizeCounts added={uncommitted.added} removed={uncommitted.removed} />
                      <span>
                        {uncommitted.files} {uncommitted.files === 1 ? "file" : "files"}
                      </span>
                    </>
                  )}
                  {uncommitted.large && <span className="tag large-tag">large</span>}
                </span>
              </Link>
            )}
          </li>
        )}
      </ol>
    </nav>
  );
}
