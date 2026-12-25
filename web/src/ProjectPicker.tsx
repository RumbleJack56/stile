import { Link } from "@tanstack/react-router";
import { ProjectSummary } from "./api";
import { IconName } from "./Icons";
import { Popover } from "./Popover";

export function ProjectPicker({ projects, to, icon, label, trigger }: { projects: ProjectSummary[]; to: "/p/$projectId" | "/p/$projectId/sessions"; icon?: IconName; label: string; trigger?: string }) {
  return (
    <Popover icon={icon} label={label} showLabel trigger={trigger} className="project-picker">
      <ul>
        {projects.map((project) => (
          <li key={project.id}>
            <Link to={to} params={{ projectId: project.id }} onClick={(event) => event.currentTarget.closest<HTMLElement>("[popover]")?.hidePopover()}>
              <span className="picker-name">{project.name}</span>
              <span className={project.missing ? "picker-path status-warn" : "picker-path"}>{project.missing ? "Folder not found" : project.path}</span>
            </Link>
          </li>
        ))}
      </ul>
    </Popover>
  );
}
