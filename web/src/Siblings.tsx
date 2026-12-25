import { Link } from "@tanstack/react-router";
import { Fragment } from "react";
import { Sibling } from "./api";

const PATHS_SHOWN = 3;

function Paths({ paths, shown = paths.length }: { paths: string[]; shown?: number }) {
  return (
    <>
      {paths.slice(0, shown).map((path, index) => (
        <Fragment key={path}>
          {index > 0 && ", "}
          <code>{path}</code>
        </Fragment>
      ))}
      {paths.length > shown && ` and ${paths.length - shown} more`}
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
          const clean = sibling.files.filter((path) => !sibling.conflicts.includes(path) && !unchecked.includes(path));
          return (
            <li key={sibling.id}>
              <Link to="/p/$projectId/s/$sessionId" params={{ projectId, sessionId: sibling.id }}>
                {sibling.title}
              </Link>
              {sibling.conflicts.length > 0 && (
                <span className="status-warn">
                  would conflict in <Paths paths={sibling.conflicts} />
                </span>
              )}
              {clean.length > 0 && (
                <span>
                  <Paths paths={clean} shown={PATHS_SHOWN} />
                </span>
              )}
              {unchecked.length > 0 && (
                <span className="muted">
                  not committed, so not checked: <Paths paths={unchecked} shown={PATHS_SHOWN} />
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
