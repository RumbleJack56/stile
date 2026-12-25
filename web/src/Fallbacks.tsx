import { ErrorComponentProps } from "@tanstack/react-router";
import { useStreamLost } from "./activity";
import { Page, PageHeading, useDocumentTitle } from "./Page";

export function StoppedStrip() {
  return (
    useStreamLost() && (
      <p className="stopped-strip" role="alert">
        Stile has stopped. Run <code>stile open</code>. What you see may be old.
      </p>
    )
  );
}

export function Pending() {
  return (
    <div className="skeletons" aria-busy="true" aria-label="Loading">
      <div className="skeleton tall" />
      <div className="skeleton" />
      <div className="skeleton" />
    </div>
  );
}

export function ErrorView({ error }: ErrorComponentProps) {
  useDocumentTitle("Something went wrong | Stile");
  const message = error instanceof Error ? error.message : String(error);
  return (
    <Page narrow>
      <div className="error-view" role="alert">
        <PageHeading>{message.split("`").map((part, index) => (index % 2 ? <code key={index}>{part}</code> : part))}</PageHeading>
      </div>
    </Page>
  );
}

export function NotFound() {
  useDocumentTitle("Page not found | Stile");
  return (
    <Page narrow>
      <PageHeading>Page not found</PageHeading>
      <p className="muted lead">
        Run <code>stile open</code> inside your repo to get a working link.
      </p>
    </Page>
  );
}
