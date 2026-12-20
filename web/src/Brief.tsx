import { useRouter } from "@tanstack/react-router";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { saveBrief } from "./api";
import { announce } from "./Announcer";
import { Icon } from "./Icons";
import { Prose } from "./Prose";

const briefLimit = 1200;

function failureText(failure: unknown): string {
  return failure instanceof Error ? failure.message : String(failure);
}

export function Brief({ projectId, sessionId, brief = "", started, compact = false }: { projectId: string; sessionId: string; brief?: string; started: boolean; compact?: boolean }) {
  const router = useRouter();
  const [expanded, setExpanded] = useState(false);
  const [cutOff, setCutOff] = useState(false);
  const prose = useRef<HTMLDivElement>(null);
  const openButton = useRef<HTMLButtonElement>(null);
  const returnFocus = useRef(false);
  const [editing, setEditing] = useState(false);
  const [text, setText] = useState(brief);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!editing && returnFocus.current) {
      returnFocus.current = false;
      openButton.current?.focus();
    }
  }, [editing]);

  useLayoutEffect(() => {
    const element = prose.current;
    if (element && !expanded) setCutOff(element.scrollHeight > element.clientHeight + 1);
  }, [brief, compact, expanded, editing]);

  function startEditing() {
    setText(brief);
    setError("");
    setEditing(true);
  }

  function cancel() {
    returnFocus.current = true;
    setEditing(false);
  }

  async function save() {
    setBusy(true);
    setError("");
    try {
      await saveBrief(projectId, sessionId, text.trim());
      await router.invalidate();
      announce("Brief saved");
      returnFocus.current = true;
      setEditing(false);
    } catch (failure) {
      setError(failureText(failure));
    }
    setBusy(false);
  }

  if (editing) {
    return (
      <form
        className="brief-form"
        onSubmit={(event) => {
          event.preventDefault();
          save();
        }}
      >
        <textarea
          value={text}
          rows={3}
          maxLength={briefLimit}
          autoFocus
          onFocus={(event) => event.currentTarget.setSelectionRange(event.currentTarget.value.length, event.currentTarget.value.length)}
          aria-label="Brief: what this session is for and why"
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Escape") {
              event.preventDefault();
              event.stopPropagation();
              cancel();
            } else if (event.key === "Enter" && (event.ctrlKey || event.metaKey)) {
              event.preventDefault();
              event.stopPropagation();
              save();
            }
          }}
        />
        {error && (
          <p className="alert" role="alert">
            {error}
          </p>
        )}
        <div className="brief-actions">
          <button type="submit" className="secondary" disabled={busy}>
            Save
          </button>
          <button type="button" className="secondary" onClick={cancel} disabled={busy}>
            Cancel
          </button>
        </div>
      </form>
    );
  }

  if (!brief) {
    if (!started) return null;
    return (
      <div className="brief-view">
        <button type="button" className="text-button" ref={openButton} onClick={startEditing}>
          Add a brief
        </button>
      </div>
    );
  }

  const folded = compact && !expanded;

  return (
    <div className="brief-view">
      <Prose text={brief} className={folded ? "brief brief-folded" : "brief"} ref={prose} />
      {compact && (cutOff || expanded) && (
        <button type="button" className="text-button" aria-expanded={expanded} onClick={() => setExpanded(!expanded)}>
          Full brief
        </button>
      )}
      <button type="button" className="icon-button small" ref={openButton} title="Edit the brief" onClick={startEditing}>
        <Icon name="pencil" size={15} />
        <span className="sr-only">Edit the brief</span>
      </button>
    </div>
  );
}
