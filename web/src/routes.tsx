import { createRootRoute, createRoute, createRouter } from "@tanstack/react-router";
import { fetchOverview, fetchProject, fetchProjects, fetchSession, fetchSessions, SessionDetail, SessionOverview, UNCOMMITTED } from "./api";
import { ErrorView, NotFound, Pending } from "./Fallbacks";
import { Home } from "./Home";
import { NewSession } from "./NewSession";
import { watchNavigation } from "./Page";
import { SessionPage } from "./SessionPage";
import { Sessions } from "./Sessions";
import { Settings } from "./Settings";
import { parseStepSearch, StepSearch } from "./steps";
import { ProjectLayout, Shell } from "./Shell";
import { replacementFor } from "./subtasks";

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

type Reviewed = { session: SessionDetail | null; replaced?: string };

async function fetchReviewed(projectId: string, sessionId: string, commit?: string, shown?: Reviewed): Promise<Reviewed> {
  if (shown?.replaced && shown.session?.selected === commit) return { session: shown.session };
  try {
    const session = await fetchSession(projectId, sessionId, commit);
    return { session, replaced: commit && session && session.selected !== commit ? commit : undefined };
  } catch (failure) {
    if (!commit) throw failure;
    const session = await fetchSession(projectId, sessionId);
    if (!session) return { session };
    if (!shown?.session?.commits.some(({ id }) => id === commit) || session.commits.some(({ id }) => id === commit)) throw failure;
    const next = replacementFor(commit, shown.session.commits, session.commits);
    return { ...(await fetchReviewed(projectId, sessionId, next?.id ?? UNCOMMITTED, { session })), replaced: commit };
  }
}

const sessionRoute = createRoute({
  getParentRoute: () => projectRoute,
  path: "s/$sessionId",
  validateSearch: (search: Record<string, unknown>): { commit?: string } & StepSearch => ({
    commit: typeof search.commit === "string" && search.commit !== "" ? search.commit : undefined,
    ...parseStepSearch(search),
  }),
  loaderDeps: ({ search }) => ({ commit: search.commit }),
  loader: async ({ params: { projectId, sessionId }, deps }): Promise<Reviewed & { overview: SessionOverview | null }> => {
    const shown = router.state.matches.find((match) => match.routeId === sessionRoute.id && match.params.projectId === projectId && match.params.sessionId === sessionId);
    const [reviewed, overview] = await Promise.all([
      fetchReviewed(projectId, sessionId, deps.commit, shown?.loaderData as Reviewed | undefined),
      deps.commit ? null : fetchOverview(projectId, sessionId),
    ]);
    return { ...reviewed, overview };
  },
  component: function SessionView() {
    const { sessionId } = sessionRoute.useParams();
    const { session, overview, replaced } = sessionRoute.useLoaderData();
    return <SessionPage project={projectRoute.useLoaderData().project} session={session} overview={overview} replaced={replaced} sessionId={sessionId} />;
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
