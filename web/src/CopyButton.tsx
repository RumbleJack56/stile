import { useEffect, useRef, useState } from "react";
import { announce } from "./Announcer";

type CopyState = "idle" | "copied" | "failed";

const messages = { copied: "Copied", failed: "Copy failed" };

export function CopyButton({ text }: { text: string }) {
  const [state, setState] = useState<CopyState>("idle");
  const timer = useRef(0);

  useEffect(() => () => clearTimeout(timer.current), []);

  function show(next: "copied" | "failed") {
    clearTimeout(timer.current);
    setState(next);
    announce(messages[next]);
    timer.current = window.setTimeout(() => setState("idle"), 1800);
  }

  function copy() {
    const written = navigator.clipboard ? navigator.clipboard.writeText(text) : Promise.reject(new Error("no clipboard"));
    written.then(
      () => show("copied"),
      () => show("failed"),
    );
  }

  return (
    <button type="button" className="secondary" onClick={copy}>
      {state === "idle" ? "Copy" : messages[state]}
    </button>
  );
}
