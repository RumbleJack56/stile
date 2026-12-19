import type { AnyRouter } from "@tanstack/react-router";
import { ReactNode, useEffect, useRef } from "react";

let focusHeadingOnMount = false;

export function watchNavigation(router: AnyRouter) {
  router.subscribe("onBeforeLoad", ({ fromLocation, pathChanged }) => {
    focusHeadingOnMount = fromLocation !== undefined && pathChanged;
  });
}

export function useDocumentTitle(title: string) {
  useEffect(() => {
    document.title = title;
  }, [title]);
}

export function PageHeading({ children }: { children: ReactNode }) {
  const heading = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    if (!focusHeadingOnMount) return;
    focusHeadingOnMount = false;
    heading.current?.focus({ preventScroll: true });
  }, []);

  return (
    <h2 ref={heading} tabIndex={-1}>
      {children}
    </h2>
  );
}
