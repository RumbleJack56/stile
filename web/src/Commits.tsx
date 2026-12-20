import { Link, useNavigate } from "@tanstack/react-router";
import { RefObject } from "react";
import { SessionDetail } from "./api";
import { announce } from "./Announcer";
import { useShortcuts } from "./keys";
import { usePaletteItems } from "./palette";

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

export type CommitMoves = {
  position: number;
  total: number;
  older: () => void;
  newer: () => void;
};

export function useCommitMoves(projectId: string, session: SessionDetail, nav: RefObject<HTMLElement | null>): CommitMoves {
  const { uncommitted, commits, selected } = session;
  const navigate = useNavigate();
  const oldestFirst = [...commits.map((commit) => commit.id).reverse(), ...(uncommitted.error ? [] : ["uncommitted"])];
  const position = oldestFirst.indexOf(selected);

  function selectCommit(commit: string) {
    return navigate({ to: "/p/$projectId/s/$sessionId", params: { projectId, sessionId: session.id }, search: { commit }, resetScroll: false, viewTransition: false });
  }

  async function showNeighbour(direction: 1 | -1) {
    const next = position + direction;
    if (next < 0 || next >= oldestFirst.length) {
      announce(direction > 0 ? "Already at the newest" : "Already at the oldest commit");
      return;
    }
    const target = oldestFirst[next];
    const focusInList = nav.current?.contains(document.activeElement) ?? false;
    await selectCommit(target);
    requestAnimationFrame(() => {
      const element = focusInList ? document.querySelector<HTMLElement>(".commits a[aria-current]") : document.getElementById("review-title");
      element?.focus({ preventScroll: true });
    });
    const subject = target === "uncommitted" ? "Uncommitted changes" : `Commit ${target.slice(0, 7)}: ${commits.find((commit) => commit.id === target)?.subject}`;
    announce(`${subject}, ${next + 1} of ${oldestFirst.length}`);
  }

  useShortcuts([
    { id: "commit-previous", group: "Commits", label: "Previous commit (older)", keys: ["["], run: () => showNeighbour(-1) },
    { id: "commit-next", group: "Commits", label: "Next commit (newer, then the uncommitted changes)", keys: ["]"], run: () => showNeighbour(1) },
    ...(uncommitted.error ? [] : [{ id: "go-uncommitted", group: "Go to" as const, label: "Uncommitted changes", keys: ["g u"], run: () => selectCommit("uncommitted") }]),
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
            keys: "g u",
            icon: "commit" as const,
            run: () => selectCommit("uncommitted"),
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

  return { position, total: oldestFirst.length, older: () => showNeighbour(-1), newer: () => showNeighbour(1) };
}

export function Commits({ projectId, session, nav }: { projectId: string; session: SessionDetail; nav: RefObject<HTMLElement | null> }) {
  const { uncommitted, commits, selected } = session;
  const uncommittedClass = `commit ${uncommitted.large ? "large" : "normal"}${uncommitted.files === 0 ? " idle" : ""}`;

  return (
    <nav className="commits" aria-label="Commits" ref={nav}>
      <a className="skip-inline" href="#diff" onClick={skipToDiff}>
        Skip to the diff
      </a>
      <ol>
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
              search={{ commit: "uncommitted" }}
              resetScroll={false}
              viewTransition={false}
              className={uncommittedClass}
              aria-current={selected === "uncommitted" ? "true" : undefined}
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
        {commits.map((commit) => (
          <li key={commit.id}>
            <Link
              to="/p/$projectId/s/$sessionId"
              params={{ projectId, sessionId: session.id }}
              search={{ commit: commit.id }}
              resetScroll={false}
              viewTransition={false}
              className={`commit ${commit.large ? "large" : "normal"}`}
              aria-current={selected === commit.id ? "true" : undefined}
            >
              <span className="commit-subject">{commit.subject}</span>
              <span className="commit-meta">
                <code>{commit.id.slice(0, 7)}</code>
                <SizeCounts added={commit.added} removed={commit.removed} />
                {commit.merge && <span className="tag">merge</span>}
                {commit.large && <span className="tag large-tag">large</span>}
              </span>
            </Link>
          </li>
        ))}
        <li className="session-start">
          Session start <code title={session.base_commit}>{session.base_commit.slice(0, 7)}</code>
        </li>
      </ol>
    </nav>
  );
}
