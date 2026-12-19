import { Link } from "@tanstack/react-router";
import { SessionDetail } from "./api";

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
  const uncommittedClass = `commit ${uncommitted.large ? "large" : "normal"}${uncommitted.files === 0 ? " idle" : ""}`;

  return (
    <nav className="commits" aria-labelledby="commits-title">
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
