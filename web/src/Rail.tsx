import { Link, useLocation } from "@tanstack/react-router";
import { ReactNode, useState } from "react";
import { ActivityMark } from "./Activity";
import { Project, ProjectSummary, Session } from "./api";
import { Icon, IconName } from "./Icons";
import { useBindings } from "./keymap";
import markUrl from "./assets/mark.webp";
import wordmarkUrl from "./assets/wordmark.webp";
import { projectsOpenKey, sessionsOpenKey, usePref } from "./prefs";
import { useShell } from "./Shell";

const sessionsShownAtFirst = 6;
const projectsShown = 5;

function RailLabel({ icon, children }: { icon: IconName; children: ReactNode }) {
  return (
    <>
      <Icon name={icon} />
      <span className="label">{children}</span>
    </>
  );
}

function RailSection({
  id,
  title,
  openKey,
  action,
  children,
}: {
  id: string;
  title: string;
  openKey: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  const [open, setOpen] = usePref<"open" | "closed">(openKey, "open");
  const isOpen = open === "open";
  return (
    <section className="rail-section" aria-labelledby={`rail-${id}-title`}>
      <div className="rail-section-head">
        <h2 id={`rail-${id}-title`}>
          <button type="button" className="rail-section-toggle" aria-expanded={isOpen} aria-controls={`rail-${id}`} onClick={() => setOpen(isOpen ? "closed" : "open")}>
            <Icon name="right" size={14} className="chevron" />
            {title}
          </button>
        </h2>
        {action}
      </div>
      <div className="rail-collapsible" data-open={isOpen} inert={!isOpen}>
        <div className="rail-collapsible-inner" id={`rail-${id}`}>
          {children}
        </div>
      </div>
    </section>
  );
}

function ProjectsSection({ project, projects }: { project: Project; projects: ProjectSummary[] }) {
  const shown = projects.filter((candidate, index) => index < projectsShown || candidate.id === project.id);
  return (
    <RailSection id="projects" title="Projects" openKey={projectsOpenKey}>
      <ul className="rail-sessions">
        {shown.map((candidate) => (
          <li key={candidate.id}>
            <Link
              to="/p/$projectId"
              params={{ projectId: candidate.id }}
              className="rail-session rail-project"
              title={candidate.path}
              aria-label={candidate.working > 0 ? `${candidate.name}, agent working` : candidate.name}
              aria-current={candidate.id === project.id ? "page" : undefined}
            >
              <span className="label">{candidate.name}</span>
              {candidate.working > 0 && (
                <span className="activity-mark" title="Agent working">
                  <span className="activity-spinner" aria-hidden="true" />
                  <span className="sr-only">Agent working</span>
                </span>
              )}
            </Link>
          </li>
        ))}
      </ul>
      {projects.length > shown.length && (
        <Link to="/" className="rail-more">
          More projects
        </Link>
      )}
    </RailSection>
  );
}

function SessionsSection({ project, sessions }: { project: Project; sessions: Session[] }) {
  const [showAll, setShowAll] = useState(false);
  const currentId = useLocation({ select: (current) => /^\/p\/[^/]+\/s\/([^/]+)/.exec(current.pathname)?.[1] });
  const shown = showAll ? sessions : sessions.filter((session, index) => index < sessionsShownAtFirst || session.id === currentId);

  return (
    <RailSection
      id="sessions"
      title="Sessions"
      openKey={sessionsOpenKey}
      action={
        <Link to="/p/$projectId" params={{ projectId: project.id }} className="icon-button small" title="New session">
          <Icon name="plus" size={16} />
          <span className="sr-only">New session</span>
        </Link>
      }
    >
      {sessions.length === 0 ? (
        <p className="rail-note">No sessions yet. Use the plus to start one.</p>
      ) : (
        <ul className="rail-sessions">
          {shown.map((session) => (
            <li key={session.id}>
              <Link to="/p/$projectId/s/$sessionId" params={{ projectId: project.id, sessionId: session.id }} className="rail-session" title={session.title}>
                <span className="label">{session.title}</span>
                <ActivityMark projectId={project.id} session={session} />
              </Link>
            </li>
          ))}
        </ul>
      )}
      {sessions.length > sessionsShownAtFirst && (
        <button type="button" className="rail-more" onClick={() => setShowAll(!showAll)} aria-expanded={showAll}>
          {showAll ? "Show fewer" : `Show all ${sessions.length}`}
        </button>
      )}
    </RailSection>
  );
}

export function Rail({
  project,
  projects,
  sessions,
  collapsed,
  toggle,
  inert,
  children,
}: {
  project: Project;
  projects: ProjectSummary[];
  sessions: Session[];
  collapsed: boolean;
  toggle: () => void;
  inert: boolean;
  children?: ReactNode;
}) {
  const { narrow, drawer } = useShell();
  const binding = useBindings();
  return (
    <aside className="rail" aria-label="Sidebar" data-collapsed={collapsed || undefined} inert={inert}>
      <div className="rail-head">
        <button
          type="button"
          className="mark-button"
          onClick={toggle}
          aria-expanded={narrow ? drawer === "rail" : !collapsed}
          aria-controls="rail-nav"
          aria-keyshortcuts={binding("toggle-rail")}
          title={`${collapsed ? "Expand the sidebar" : "Collapse the sidebar"} (${binding("toggle-rail")})`}
        >
          <img src={markUrl} alt="" width="30" height="26" />
          <span className="sr-only">{narrow ? "Close the sidebar" : collapsed ? "Expand the sidebar" : "Collapse the sidebar"}</span>
        </button>
        {!narrow && !collapsed && (
          <Link to="/" className="wordmark" title="All projects">
            <img src={wordmarkUrl} alt="Stile, all projects" width="98" height="26" />
          </Link>
        )}
      </div>
      <nav className="rail-nav" id="rail-nav" aria-label="Project">
        <Link to="/p/$projectId" params={{ projectId: project.id }} activeOptions={{ exact: true }} className="rail-link" title="New session">
          <RailLabel icon="plus">New session</RailLabel>
        </Link>
        {collapsed ? (
          <Link to="/p/$projectId/sessions" params={{ projectId: project.id }} activeOptions={{ exact: true }} className="rail-link" title="Sessions">
            <RailLabel icon="sessions">Sessions</RailLabel>
          </Link>
        ) : (
          <>
            <ProjectsSection project={project} projects={projects} />
            <SessionsSection project={project} sessions={sessions} />
          </>
        )}
      </nav>
      <nav className="rail-foot" aria-label="Settings">
        <Link to="/p/$projectId/settings" params={{ projectId: project.id }} activeOptions={{ exact: true }} className="rail-link" title="Settings">
          <RailLabel icon="settings">Settings</RailLabel>
        </Link>
      </nav>
      {children}
    </aside>
  );
}
