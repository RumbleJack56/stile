import { createRootRoute, createRoute, createRouter } from "@tanstack/react-router";
import { fetchOverview, fetchProject, fetchProjects, fetchSession, fetchSessions } from "./api";
import { ErrorView, NotFound, Pending } from "./Fallbacks";
import { Home } from "./Home";
import { NewSession } from "./NewSession";
import { watchNavigation } from "./Page";
import { SessionPage } from "./SessionPage";
import { Sessions } from "./Sessions";
import { Settings } from "./Settings";
import { parseStepSearch, StepSearch } from "./steps";
import { ProjectLayout, Shell } from "./Shell";

const rootRoute = createRootRoute({ component: Shell });

const homeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  loader: fetchProjects,
  component: function HomeView() {
    return <Home projects={homeRoute.useLoaderData()} />;
  },
});

const projectRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/p/$projectId",
  loader: async ({ params }) => {
    const [project, sessions, projects] = await Promise.all([fetchProject(params.projectId), fetchSessions(params.projectId), fetchProjects()]);
    return { project, sessions, projects };
  },
  component: ProjectLayout,
});

const newSessionRoute = createRoute({
  getParentRoute: () => projectRoute,
  path: "/",
  component: function NewSessionView() {
    return <NewSession project={projectRoute.useLoaderData().project} />;
  },
});

const sessionsRoute = createRoute({
  getParentRoute: () => projectRoute,
  path: "sessions",
  component: function SessionsView() {
    const { project, sessions } = projectRoute.useLoaderData();
    return <Sessions project={project} sessions={sessions} />;
  },
});

const settingsRoute = createRoute({
  getParentRoute: () => projectRoute,
  path: "settings",
  component: function SettingsView() {
    return <Settings project={projectRoute.useLoaderData().project} />;
  },
});

const sessionRoute = createRoute({
  getParentRoute: () => projectRoute,
  path: "s/$sessionId",
  validateSearch: (search: Record<string, unknown>): { commit?: string } & StepSearch => ({
    commit: typeof search.commit === "string" && search.commit !== "" ? search.commit : undefined,
    ...parseStepSearch(search),
  }),
  loaderDeps: ({ search }) => ({ commit: search.commit }),
  // Without a commit the page is the session overview, which also needs every subtask's hunks; with one it is the review.
  loader: async ({ params, deps }) => {
    const [session, overview] = await Promise.all([
      fetchSession(params.projectId, params.sessionId, deps.commit),
      deps.commit ? null : fetchOverview(params.projectId, params.sessionId),
    ]);
    return { session, overview };
  },
  component: function SessionView() {
    const { sessionId } = sessionRoute.useParams();
    const { session, overview } = sessionRoute.useLoaderData();
    return <SessionPage project={projectRoute.useLoaderData().project} session={session} overview={overview} sessionId={sessionId} />;
  },
});

const routeTree = rootRoute.addChildren([homeRoute, projectRoute.addChildren([newSessionRoute, sessionsRoute, settingsRoute, sessionRoute])]);

export const router = createRouter({
  routeTree,
  defaultPreload: "intent",
  defaultStaleTime: 0,
  defaultGcTime: 0,
  defaultPendingMs: 150,
  defaultPendingMinMs: 250,
  defaultViewTransition: true,
  scrollRestoration: true,
  defaultPendingComponent: Pending,
  defaultErrorComponent: ErrorView,
  defaultNotFoundComponent: NotFound,
});

watchNavigation(router);

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
