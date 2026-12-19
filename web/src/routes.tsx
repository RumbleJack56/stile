import { createRootRoute, createRoute, createRouter } from "@tanstack/react-router";
import { fetchProject, fetchSession, fetchSessions } from "./api";
import { NewSession } from "./NewSession";
import { watchNavigation } from "./Page";
import { SessionPage } from "./SessionPage";
import { Sessions } from "./Sessions";
import { parseStepSearch, StepSearch } from "./steps";
import { ErrorView, Home, NotFound, Pending, ProjectLayout, Shell } from "./Shell";

const rootRoute = createRootRoute({ component: Shell });

const homeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  component: Home,
});

const projectRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/p/$projectId",
  loader: ({ params }) => fetchProject(params.projectId),
  staleTime: 60_000,
  component: function ProjectView() {
    return <ProjectLayout project={projectRoute.useLoaderData()} />;
  },
});

const newSessionRoute = createRoute({
  getParentRoute: () => projectRoute,
  path: "/",
  component: function NewSessionView() {
    return <NewSession project={projectRoute.useLoaderData()} />;
  },
});

const sessionsRoute = createRoute({
  getParentRoute: () => projectRoute,
  path: "sessions",
  loader: ({ params }) => fetchSessions(params.projectId),
  component: function SessionsView() {
    return <Sessions project={projectRoute.useLoaderData()} sessions={sessionsRoute.useLoaderData()} />;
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
  loader: ({ params, deps }) => fetchSession(params.projectId, params.sessionId, deps.commit),
  component: function SessionView() {
    const { sessionId } = sessionRoute.useParams();
    return <SessionPage project={projectRoute.useLoaderData()} session={sessionRoute.useLoaderData()} sessionId={sessionId} />;
  },
});

const routeTree = rootRoute.addChildren([homeRoute, projectRoute.addChildren([newSessionRoute, sessionsRoute, sessionRoute])]);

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
