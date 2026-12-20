import { useEffect, useState } from "react";
import { announce } from "./Announcer";
import { ActionId, actionIds, actions, bindingProblem, groups, rebind, resetAllBindings, resetBinding, useBindings, useOverriddenActions } from "./keymap";

const modifierKeys = new Set(["Shift", "Control", "Alt", "AltGraph", "Meta", "CapsLock"]);

function Caps({ binding }: { binding: string }) {
  return (
    <span className="keycaps">
      {binding.split(" ").map((key, index) => (
        <kbd key={index}>{key === "Escape" ? "Esc" : key}</kbd>
      ))}
    </span>
  );
}

function Row({ id }: { id: ActionId }) {
  const binding = useBindings()(id);
  const changed = useOverriddenActions().has(id);
  const [capturing, setCapturing] = useState(false);
  const [typed, setTyped] = useState<string[]>([]);
  const [problem, setProblem] = useState("");
  const fixed = "fixed" in actions[id];
  const label = actions[id].label;

  function stop() {
    setCapturing(false);
    setTyped([]);
    setProblem("");
  }

  function save() {
    const next = typed.join(" ");
    const found = typed.length === 0 ? "Press a key first." : bindingProblem(id, next);
    if (found) {
      setProblem(found);
      return;
    }
    rebind(id, next);
    stop();
    announce(`${label.replace(/ \(.*\)$/, "")} is now ${next}`);
  }

  useEffect(() => {
    if (!capturing) return;
    function onKeyDown(event: KeyboardEvent) {
      event.preventDefault();
      event.stopImmediatePropagation();
      if (modifierKeys.has(event.key)) return;
      if (event.key === "Escape") {
        stop();
        return;
      }
      if (event.key === "Enter") {
        save();
        return;
      }
      setProblem("");
      if (event.key === "Backspace") {
        setTyped((current) => current.slice(0, -1));
        return;
      }
      if (event.ctrlKey || event.metaKey || event.altKey) {
        setProblem("Ctrl, ⌘ and Alt combinations are not used.");
        return;
      }
      if ([...event.key].length !== 1 || event.key === " ") {
        setProblem("Use a letter, digit or symbol.");
        return;
      }
      setTyped((current) => (current.length >= 2 ? [event.key] : [...current, event.key]));
    }
    window.addEventListener("keydown", onKeyDown, true);
    return () => window.removeEventListener("keydown", onKeyDown, true);
  }, [capturing, typed]);

  return (
    <li className="key-row" data-capturing={capturing || undefined}>
      <span className="key-label">{label.replace(/ \(.*\)$/, "")}</span>
      {capturing ? (
        <span className="key-capture">
          <span className="key-typed" aria-live="polite">
            {typed.length === 0 ? <span className="muted">Press the new key</span> : <Caps binding={typed.join(" ")} />}
          </span>
          <button type="button" className="secondary" onClick={save}>
            Save
          </button>
          <button type="button" className="secondary" onClick={stop}>
            Cancel
          </button>
        </span>
      ) : (
        <span className="key-current">
          <Caps binding={binding} />
          {fixed ? (
            <span className="muted key-fixed">Fixed</span>
          ) : (
            <>
              <button type="button" className="secondary" onClick={() => setCapturing(true)} aria-label={`Change the key for ${label.replace(/ \(.*\)$/, "")}`}>
                Change
              </button>
              {changed && (
                <button type="button" className="secondary" onClick={() => resetBinding(id)} aria-label={`Reset the key for ${label.replace(/ \(.*\)$/, "")}`}>
                  Reset
                </button>
              )}
            </>
          )}
        </span>
      )}
      {problem && (
        <p className="alert key-problem" role="alert">
          {problem}
        </p>
      )}
    </li>
  );
}

export function KeyBindings() {
  const changed = useOverriddenActions().size > 0;
  return (
    <div className="key-bindings">
      {groups.map((group) => {
        const ids = actionIds.filter((id) => actions[id].group === group);
        if (ids.length === 0) return null;
        return (
          <section key={group} className="key-group" aria-label={group}>
            <h3>{group}</h3>
            <ul>
              {ids.map((id) => (
                <Row key={id} id={id} />
              ))}
            </ul>
          </section>
        );
      })}
      {changed && (
        <button type="button" className="secondary" onClick={resetAllBindings}>
          Reset all keys
        </button>
      )}
    </div>
  );
}
