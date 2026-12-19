import { useEffect, useRef, useState } from "react";

type CopyState = "idle" | "copied" | "failed";

const messages = { copied: "Copied", failed: "Copy failed" };

export function CopyButton({ text }: { text: string }) {
  const [state, setState] = useState<CopyState>("idle");
  const timer = useRef(0);

  useEffect(() => () => clearTimeout(timer.current), []);

  function show(next: CopyState) {
    clearTimeout(timer.current);
    setState(next);
    timer.current = window.setTimeout(() => setState("idle"), 1800);
  }

  function copy() {
    const written = navigator.clipboard ? navigator.clipboard.writeText(text) : Promise.reject(new Error("no clipboard"));
    written.then(
      () => show("copied"),
      () => show("failed"),
    );
  }

  const message = state === "idle" ? "" : messages[state];
  return (
    <>
      <button type="button" className="secondary" onClick={copy}>
        {message || "Copy"}
      </button>
      <span className="sr-only" role="status">
        {message}
      </span>
    </>
  );
}
