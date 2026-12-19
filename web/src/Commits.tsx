import { Link, useNavigate } from "@tanstack/react-router";
import { useRef } from "react";
import { SessionDetail } from "./api";
import { announce } from "./Announcer";
import { useShortcuts } from "./keys";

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

export function Commits({ projectId, session }: { projectId: string; session: SessionDetail }) {
  const { uncommitted, commits, selected } = session;
  const navigate = useNavigate();
  const nav = useRef<HTMLElement>(null);
  const oldestFirst = [...commits.map((commit) => commit.id).reverse(), ...(uncommitted.error ? [] : ["uncommitted"])];

  async function showNeighbour(direction: 1 | -1) {
    const position = oldestFirst.indexOf(selected) + direction;
    if (position < 0 || position >= oldestFirst.length) {
      announce(direction > 0 ? "Already at the newest" : "Already at the oldest commit");
      return;
    }
    const target = oldestFirst[position];
    const focusInList = nav.current?.contains(document.activeElement) ?? false;
    await navigate({
      to: "/p/$projectId/s/$sessionId",
      params: { projectId, sessionId: session.id },
      search: { commit: target },
      resetScroll: false,
      viewTransition: false,
    });
    requestAnimationFrame(() => {
      const next = focusInList ? document.querySelector<HTMLElement>(".commits a[aria-current]") : document.getElementById("review-title");
      next?.focus({ preventScroll: true });
    });
    const subject = target === "uncommitted" ? "Uncommitted changes" : `Commit ${target.slice(0, 7)}: ${commits.find((commit) => commit.id === target)?.subject}`;
    announce(`${subject}, ${position + 1} of ${oldestFirst.length}`);
  }

  useShortcuts([
    { id: "commit-previous", group: "Commits", label: "Previous commit (older)", keys: ["["], run: () => showNeighbour(-1) },
    { id: "commit-next", group: "Commits", label: "Next commit (newer, then the uncommitted changes)", keys: ["]"], run: () => showNeighbour(1) },
  ]);

  const uncommittedClass = `commit ${uncommitted.large ? "large" : "normal"}${uncommitted.files === 0 ? " idle" : ""}`;

  return (
    <nav className="commits" aria-labelledby="commits-title" ref={nav}>
      <h3 id="commits-title">Commits</h3>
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
