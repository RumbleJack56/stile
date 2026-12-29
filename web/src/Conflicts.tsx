import { Link } from "@tanstack/react-router";
import { ReactNode } from "react";
import { ApplyConflict, Commit } from "./api";

const CONFLICTS_SHOWN = 5;
const COMMITS_SHOWN = 3;

function Side({ label, commits, show }: { label: string; commits: Commit[]; show: (commit: Commit) => ReactNode }) {
  if (commits.length === 0) return null;
  return (
    <>
      <dt>{label}</dt>
      {commits.slice(0, COMMITS_SHOWN).map((commit) => (
        <dd key={commit.id}>{show(commit)}</dd>
      ))}
      {commits.length > COMMITS_SHOWN && <dd className="muted">and {commits.length - COMMITS_SHOWN} more</dd>}
    </>
  );
}

export function Conflicts({ conflicts, branch, projectId, sessionId }: { conflicts: ApplyConflict[]; branch: string; projectId: string; sessionId: string }) {
  return (
    <ul className="next-conflicts" aria-label="Files that conflict">
      {conflicts.slice(0, CONFLICTS_SHOWN).map((conflict) => (
        <li key={conflict.file}>
          <code>{conflict.file}</code>
          <dl>
            <Side
              label="This session"
              commits={conflict.session}
              show={(commit) => (
                <Link to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId }} search={{ commit: commit.id }}>
                  {commit.subject}
                </Link>
              )}
            />
            <Side label={`On ${branch}`} commits={conflict.branch} show={(commit) => commit.subject} />
          </dl>
        </li>
      ))}
      {conflicts.length > CONFLICTS_SHOWN && <li className="muted">and {conflicts.length - CONFLICTS_SHOWN} more</li>}
    </ul>
  );
}
