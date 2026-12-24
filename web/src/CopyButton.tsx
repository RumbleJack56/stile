import { useEffect, useRef, useState } from "react";
import { announce, toast } from "./Announcer";
import { Icon } from "./Icons";

type CopyState = "idle" | "copied" | "failed";

const messages = { copied: "Copied", failed: "Copy failed" };

export async function copyToClipboard(text: string, visible = false): Promise<boolean> {
  const say = visible ? toast : announce;
  try {
    await navigator.clipboard.writeText(text);
    say(messages.copied);
    return true;
  } catch {
    say(messages.failed);
    return false;
  }
}

export function CopyButton({ text, label = "Copy path", primary }: { text: string; label?: string; primary?: boolean }) {
  const [state, setState] = useState<CopyState>("idle");
  const timer = useRef(0);

  useEffect(() => () => clearTimeout(timer.current), []);

  function show(next: "copied" | "failed") {
    clearTimeout(timer.current);
    setState(next);
    timer.current = window.setTimeout(() => setState("idle"), 1800);
  }

  async function copy() {
    show((await copyToClipboard(text)) ? "copied" : "failed");
  }

  return (
    <button type="button" className={primary ? undefined : "secondary"} onClick={copy}>
      <Icon name={state === "copied" ? "check" : "copy"} size={15} />
      {state === "idle" ? label : messages[state]}
    </button>
  );
}
