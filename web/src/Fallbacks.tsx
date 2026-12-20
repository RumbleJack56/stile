import { ErrorComponentProps } from "@tanstack/react-router";
import { Page, PageHeading, useDocumentTitle } from "./Page";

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
  return (
    <Page narrow>
      <PageHeading>Something went wrong</PageHeading>
      <p className="alert" role="alert">
        {error instanceof Error ? error.message : String(error)}
      </p>
    </Page>
  );
}

export function NotFound() {
  useDocumentTitle("Page not found | Stile");
  return (
    <Page narrow>
      <PageHeading>Page not found</PageHeading>
      <p className="muted lead">Run `stile open` inside your repo to get a working link.</p>
    </Page>
  );
}
