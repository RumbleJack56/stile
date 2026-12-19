import { createRootRoute, createRoute, createRouter } from "@tanstack/react-router";
import { fetchProject, fetchSessions } from "./api";
import { NewSession } from "./NewSession";
import { watchNavigation } from "./Page";
import { SessionPage } from "./SessionPage";
import { Sessions } from "./Sessions";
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

const sessionListRoute = createRoute({
  getParentRoute: () => projectRoute,
  id: "session-list",
  loader: ({ params }) => fetchSessions(params.projectId),
});

const sessionsRoute = createRoute({
  getParentRoute: () => sessionListRoute,
  path: "sessions",
  component: function SessionsView() {
    return <Sessions project={projectRoute.useLoaderData()} sessions={sessionListRoute.useLoaderData()} />;
  },
});

const sessionRoute = createRoute({
  getParentRoute: () => sessionListRoute,
  path: "s/$sessionId",
  component: function SessionView() {
    const { sessionId } = sessionRoute.useParams();
    return <SessionPage project={projectRoute.useLoaderData()} sessions={sessionListRoute.useLoaderData()} sessionId={sessionId} />;
  },
});

const routeTree = rootRoute.addChildren([
  homeRoute,
  projectRoute.addChildren([newSessionRoute, sessionListRoute.addChildren([sessionsRoute, sessionRoute])]),
]);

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
