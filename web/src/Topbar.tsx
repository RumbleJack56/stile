import { Link, useLocation, useMatch, useRouterState } from "@tanstack/react-router";
import { Project } from "./api";
import { Icon } from "./Icons";
import { useBindings } from "./keymap";
import markUrl from "./assets/mark.webp";
import wordmarkUrl from "./assets/wordmark.webp";
import { modifierName, showPalette } from "./Palette";
import { railKey, usePref } from "./prefs";
import { useShell } from "./Shell";

function Breadcrumbs({ project }: { project: Project }) {
  const sessionId = useLocation({ select: (current) => /^\/p\/[^/]+\/s\/([^/]+)/.exec(current.pathname)?.[1] });
  const sessionTitle = useMatch({ from: "/p/$projectId", shouldThrow: false })?.loaderData?.sessions.find((session) => session.id === sessionId)?.title;

  return (
    <nav className="crumbs" aria-label="Breadcrumb">
      <ol>
        <li>
          <Link to="/p/$projectId/sessions" params={{ projectId: project.id }} className="crumb" title={`${project.path}: all sessions`} activeOptions={{ exact: true }}>
            {project.name}
          </Link>
        </li>
        {sessionTitle && (
          <li>
            <span className="crumb-sep" aria-hidden="true">
              /
            </span>
            <span className="crumb crumb-current" aria-current="page" title={sessionTitle}>
              {sessionTitle}
            </span>
          </li>
        )}
      </ol>
    </nav>
  );
}

export function Topbar({ project }: { project?: Project }) {
  const { narrow, hasPanel, panelOpen, togglePanel, openDrawer, drawer } = useShell();
  const modifier = modifierName();
  const binding = useBindings();
  const loading = useRouterState({ select: (state) => state.isLoading });
  const panelShown = narrow ? drawer === "panel" : panelOpen;
  const [rail] = usePref<"expanded" | "collapsed">(railKey, "expanded");
  const wordmarkInRail = Boolean(project) && !narrow && rail === "expanded";

  return (
    <header className="topbar">
      <span className="progress" data-active={loading || undefined} aria-hidden="true" />
      {narrow && project && (
        <button type="button" className="mark-button" onClick={() => openDrawer("rail")} aria-expanded={drawer === "rail"} aria-controls="rail-nav">
          <img src={markUrl} alt="" width="30" height="26" />
          <span className="sr-only">Open the sidebar</span>
        </button>
      )}
      {!wordmarkInRail && (
        <Link to="/" className="wordmark" title="All projects">
          <img src={wordmarkUrl} alt="Stile, all projects" width="98" height="26" />
        </Link>
      )}
      {hasPanel && (
        <button
          type="button"
          className="icon-button panel-toggle"
          onClick={togglePanel}
          aria-expanded={panelShown}
          aria-controls="review-panel"
          aria-keyshortcuts={binding("toggle-panel")}
          title={`${panelShown ? "Hide the review panel" : "Show the review panel"} (${binding("toggle-panel")})`}
        >
          <Icon name="panel" />
          <span className="sr-only">{panelShown ? "Hide the review panel" : "Show the review panel"}</span>
        </button>
      )}
      {project && <Breadcrumbs project={project} />}
      <button type="button" className="search-trigger" onClick={showPalette} aria-keyshortcuts="/ Control+K Meta+K">
        <Icon name="search" size={16} />
        <span className="search-label">Search</span>
        <span className="search-keys" aria-hidden="true">
          <kbd>{modifier}</kbd>
          <kbd>K</kbd>
        </span>
        <span className="sr-only">, {modifier} K</span>
      </button>
    </header>
  );
}
