import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./fonts.css";
import "./styles/index.css";
import { startActivityStream } from "./activity";
import { startPrefs } from "./prefs";
import { router } from "./routes";

startPrefs();
startActivityStream((scope) => {
  router.invalidate(scope === "session" ? { filter: (match) => match.routeId === "/p/$projectId/s/$sessionId" } : undefined);
});

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);
