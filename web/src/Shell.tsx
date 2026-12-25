import { Outlet, useLocation, useMatch, useNavigate } from "@tanstack/react-router";
import { createContext, CSSProperties, ReactNode, useContext, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Announcer, toast } from "./Announcer";
import { StoppedStrip } from "./Fallbacks";
import { Keyboard, showShortcuts } from "./Keyboard";
import { useShortcuts } from "./keys";
import { useBindings } from "./keymap";
import { Palette } from "./Palette";
import { usePaletteItems } from "./palette";
import { changeTheme, nextTheme, panelKey, panelWidthKey, railKey, railWidthKey, Theme, themeKey, usePixelPref, usePref } from "./prefs";
import { Rail } from "./Rail";
import { Resizer } from "./Resizer";
import { Topbar } from "./Topbar";
import { useMedia } from "./useMedia";

type Drawer = "rail" | "panel" | null;

type ShellState = {
  panelSlot: HTMLElement | null;
  topSlot: HTMLElement | null;
  setTopSlot: (element: HTMLElement | null) => void;
  hasPanel: boolean;
  setHasPanel: (value: boolean) => void;
  panelOpen: boolean;
  togglePanel: () => void;
  drawer: Drawer;
  openDrawer: (drawer: "rail" | "panel") => void;
  closeDrawer: (restoreFocus?: boolean) => void;
  narrow: boolean;
};

const railWidths = { fallback: 232, min: 192, max: 384 };
const panelWidths = { fallback: 328, min: 256, max: 560 };

const ShellContext = createContext<ShellState | null>(null);

export function useShell(): ShellState {
  const state = useContext(ShellContext);
  if (!state) throw new Error("useShell must be used inside the Shell");
  return state;
}

export function SidePanel({ children }: { children: ReactNode }) {
  const { panelSlot, setHasPanel } = useShell();
  useEffect(() => {
    setHasPanel(true);
    return () => setHasPanel(false);
  }, [setHasPanel]);
  return panelSlot ? createPortal(<div className="panel">{children}</div>, panelSlot) : null;
}

export function TopSlot({ children }: { children: ReactNode }) {
  const { topSlot } = useShell();
  return topSlot && createPortal(children, topSlot);
}

function skipToMain(event: React.MouseEvent) {
  event.preventDefault();
  document.getElementById("main")?.focus();
}

const themeNames: Record<Theme, string> = { system: "match the system", light: "light", dark: "dark" };

function cycleTheme(theme: Theme) {
  const next = nextTheme(theme);
  changeTheme(next);
  toast(`Theme: ${themeNames[next]}`);
}

const themeChoices: { theme: Theme; label: string; icon: "monitor" | "sun" | "moon" }[] = [
  { theme: "system", label: "Match the system", icon: "monitor" },
  { theme: "light", label: "Light theme", icon: "sun" },
  { theme: "dark", label: "Dark theme", icon: "moon" },
];

export function Shell() {
  const navigate = useNavigate();
  const binding = useBindings();
  const narrow = useMedia("(max-width: 63.99rem)");
  const [panelSlot, setPanelSlot] = useState<HTMLElement | null>(null);
  const [hasPanel, setHasPanel] = useState(false);
  const [topSlot, setTopSlot] = useState<HTMLElement | null>(null);
  const [drawer, setDrawer] = useState<Drawer>(null);
  const [rail, setRail] = usePref<"expanded" | "collapsed">(railKey, "expanded");
  const [panel, setPanel] = usePref<"open" | "closed">(panelKey, "open");
  const [theme] = usePref<Theme>(themeKey, "system");
  const [railWidth, setRailWidth] = usePixelPref(railWidthKey, railWidths.fallback, railWidths.min, railWidths.max);
  const [panelWidth, setPanelWidth] = usePixelPref(panelWidthKey, panelWidths.fallback, panelWidths.min, panelWidths.max);
  const opener = useRef<HTMLElement | null>(null);
  const location = useLocation({ select: (current) => `${current.pathname}${current.searchStr}` });
  const projectMatch = useMatch({ from: "/p/$projectId", shouldThrow: false });
  const project = projectMatch?.loaderData?.project;
  const sessions = projectMatch?.loaderData?.sessions ?? [];
  const projects = projectMatch?.loaderData?.projects ?? [];
  const collapsed = rail === "collapsed";
  const panelOpen = panel === "open";

  function openDrawer(next: "rail" | "panel") {
    opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    setDrawer(next);
  }

  function closeDrawer(restoreFocus = true) {
    setDrawer(null);
    if (!restoreFocus) return;
    requestAnimationFrame(() => {
      if (opener.current?.isConnected) opener.current.focus({ preventScroll: true });
    });
  }

  useEffect(() => {
    setDrawer(null);
  }, [location]);

  useEffect(() => {
    if (!narrow) setDrawer(null);
  }, [narrow]);

  useEffect(() => {
    if (!drawer) return;
    const target = document.querySelector<HTMLElement>(drawer === "rail" ? ".rail" : ".panel-column");
    requestAnimationFrame(() => target?.querySelector<HTMLElement>("a[href], button")?.focus({ preventScroll: true }));
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape" && !document.querySelector("dialog:modal")) {
        event.stopPropagation();
        closeDrawer();
      }
    }
    document.addEventListener("keydown", onKeyDown, true);
    return () => document.removeEventListener("keydown", onKeyDown, true);
  }, [drawer]);

  function toggleRail() {
    if (narrow) {
      if (drawer === "rail") closeDrawer();
      else openDrawer("rail");
    } else setRail(collapsed ? "expanded" : "collapsed");
  }

  function togglePanel() {
    if (narrow) {
      if (drawer === "panel") closeDrawer();
      else openDrawer("panel");
    } else setPanel(panelOpen ? "closed" : "open");
  }

  const goProjects = () => navigate({ to: "/" });
  const goNew = () => project && navigate({ to: "/p/$projectId", params: { projectId: project.id } });
  const goSessions = () => project && navigate({ to: "/p/$projectId/sessions", params: { projectId: project.id } });
  const goSettings = () => project && navigate({ to: "/p/$projectId/settings", params: { projectId: project.id } });

  useShortcuts([
    { id: "go-projects", run: goProjects },
    ...(project
      ? [
          { id: "go-new" as const, run: goNew },
          { id: "go-sessions" as const, run: goSessions },
          { id: "go-settings" as const, run: goSettings },
          { id: "toggle-rail" as const, run: toggleRail },
        ]
      : []),
    ...(hasPanel ? [{ id: "toggle-panel" as const, run: togglePanel }] : []),
    { id: "theme", run: () => cycleTheme(theme) },
  ]);

  usePaletteItems([
    { id: "go-projects", group: "Go to", label: "Home", keys: binding("go-projects"), icon: "folder", run: goProjects },
    ...(project
      ? [
          { id: "go-new", group: "Go to" as const, label: "New session", keys: binding("go-new"), icon: "plus" as const, run: goNew },
          { id: "go-sessions", group: "Go to" as const, label: "All sessions", keys: binding("go-sessions"), icon: "sessions" as const, run: goSessions },
          { id: "go-settings", group: "Go to" as const, label: "Settings", keys: binding("go-settings"), icon: "settings" as const, run: goSettings },
          ...sessions.map((session) => ({
            id: `session-${session.id}`,
            group: "Sessions" as const,
            label: session.title,
            detail: session.archived && "Archived",
            icon: "sessions" as const,
            run: () => navigate({ to: "/p/$projectId/s/$sessionId", params: { projectId: project.id, sessionId: session.id } }),
          })),
          { id: "rail", group: "Actions" as const, label: collapsed ? "Expand the sidebar" : "Collapse the sidebar", keys: binding("toggle-rail"), icon: "panel" as const, run: toggleRail },
        ]
      : []),
    ...(hasPanel ? [{ id: "panel", group: "Actions" as const, label: panelOpen ? "Hide the review panel" : "Show the review panel", keys: binding("toggle-panel"), icon: "panel" as const, run: togglePanel }] : []),
    { id: "shortcuts", group: "Actions", label: "Keyboard shortcuts", keys: binding("shortcuts"), icon: "keyboard", run: showShortcuts },
    ...themeChoices.map((choice) => ({ id: `theme-${choice.theme}`, group: "Appearance" as const, label: choice.label, icon: choice.icon, run: () => changeTheme(choice.theme) })),
  ]);

  const state: ShellState = { panelSlot, topSlot, setTopSlot, hasPanel, setHasPanel, panelOpen, togglePanel, drawer, openDrawer, closeDrawer, narrow };
  const panelHidden = !hasPanel || (!narrow && !panelOpen);
  const widths = { "--rail-open": `${railWidth}px`, "--panel-w": `${panelWidth}px` } as CSSProperties;

  return (
    <ShellContext.Provider value={state}>
      <a className="skip" href="#main" onClick={skipToMain}>
        Skip to content
      </a>
      <Announcer />
      <div className="app" style={widths} data-rail={project ? (collapsed ? "collapsed" : "expanded") : "none"} data-drawer={narrow ? (drawer ?? "closed") : undefined}>
        {project && (
          <Rail project={project} projects={projects} sessions={sessions} collapsed={collapsed && !narrow} toggle={toggleRail} inert={narrow && drawer !== "rail"}>
            {!narrow && !collapsed && (
              <Resizer label="Sidebar width" value={railWidth} min={railWidths.min} max={railWidths.max} fallback={railWidths.fallback} onChange={setRailWidth} />
            )}
          </Rail>
        )}
        <div className="frame">
          <Topbar project={project} />
          <div className="body">
            <aside className="panel-column" aria-label="Review navigator" data-hidden={panelHidden || undefined} inert={panelHidden || (narrow && drawer !== "panel")}>
              <div className="panel-slot" id="review-panel" ref={setPanelSlot} />
              {!narrow && (
                <Resizer label="Review panel width" value={panelWidth} min={panelWidths.min} max={panelWidths.max} fallback={panelWidths.fallback} onChange={setPanelWidth} />
              )}
            </aside>
            <main id="main" tabIndex={-1}>
              <Outlet />
            </main>
          </div>
          <StoppedStrip />
        </div>
        {narrow && drawer && <div className="scrim" onClick={() => closeDrawer()} aria-hidden="true" />}
      </div>
      <Palette />
      <Keyboard />
    </ShellContext.Provider>
  );
}

export function ProjectLayout() {
  return <Outlet />;
}
