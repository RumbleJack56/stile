import { Link } from "@tanstack/react-router";
import { Fragment } from "react";
import { Sibling } from "./api";

const PATHS_SHOWN = 3;

function Paths({ paths }: { paths: string[] }) {
  return (
    <>
      {paths.slice(0, PATHS_SHOWN).map((path, index) => (
        <Fragment key={path}>
          {index > 0 && ", "}
          <code>{path}</code>
        </Fragment>
      ))}
      {paths.length > PATHS_SHOWN && ` and ${paths.length - PATHS_SHOWN} more`}
    </>
  );
}

export function Siblings({ siblings, projectId }: { siblings: Sibling[]; projectId: string }) {
  return (
    <section className="siblings" aria-labelledby="siblings-title">
      <h3 id="siblings-title">Shares files with</h3>
      <ul>
        {siblings.map((sibling) => {
          const unchecked = sibling.uncommitted.filter((path) => !sibling.conflicts.includes(path));
          return (
            <li key={sibling.id}>
              <Link to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId: sibling.id }}>
                {sibling.title}
              </Link>
              <span>
                <Paths paths={sibling.files} />
              </span>
              {sibling.conflicts.length > 0 && (
                <span className="status-warn">
                  would conflict in <Paths paths={sibling.conflicts} />
                </span>
              )}
              {unchecked.length > 0 && (
                <span className="muted">
                  not committed, so not checked: <Paths paths={unchecked} />
                </span>
              )}
            </li>
          );
        })}
      </ul>
      <p className="muted">Changes can merge cleanly and still be wrong together.</p>
    </section>
  );
}
