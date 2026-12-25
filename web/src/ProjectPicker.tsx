import { Link } from "@tanstack/react-router";
import { useId, useRef } from "react";
import { ProjectSummary } from "./api";
import { Icon, IconName } from "./Icons";

export function ProjectPicker({ projects, icon, label, trigger }: { projects: ProjectSummary[]; icon?: IconName; label: string; trigger: string }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const close = () => dialog.current?.close();

  function open() {
    dialog.current?.showModal();
    dialog.current?.querySelector<HTMLElement>(".picker-project")?.focus();
  }

  return (
    <>
      <button type="button" className={trigger} aria-haspopup="dialog" onClick={open}>
        {icon && <Icon name={icon} size={15} />}
        {label}
      </button>
      <dialog ref={dialog} className="project-picker" aria-labelledby={titleId} {...({ closedby: "any" } as object)}>
        <form method="dialog" className="dialog-head">
          <h1 id={titleId}>Open project</h1>
          <button type="submit" className="secondary">
            Close
          </button>
        </form>
        <ul>
          {projects.map((project) => (
            <li key={project.id}>
              <Link className="picker-project" to="/p/$projectId/sessions" params={{ projectId: project.id }} onClick={close}>
                <span className="picker-name">{project.name}</span>
                <span className={project.missing ? "picker-path status-warn" : "picker-path"}>{project.missing ? "Folder not found" : project.path}</span>
              </Link>
              {!project.missing && (
                <Link className="button secondary small" to="/p/$projectId" params={{ projectId: project.id }} aria-label={`New session in ${project.name}`} onClick={close}>
                  New session
                </Link>
              )}
            </li>
          ))}
        </ul>
      </dialog>
    </>
  );
}
