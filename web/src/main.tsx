import { RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import "./fonts.css";
import "./styles/index.css";
import { startActivityStream } from "./activity";
import { startPrefs } from "./prefs";
import { router } from "./routes";

startPrefs();
startActivityStream(() => router.invalidate());

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);
