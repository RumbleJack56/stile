import { Fragment, useRef } from "react";
import { groups, useKeyboard, useRegisteredShortcuts, useShortcuts } from "./keys";

const keyNames: Record<string, string> = { Escape: "Esc" };

function KeyCaps({ sequence }: { sequence: string }) {
  return (
    <span className="keycaps">
      {sequence.split(" ").map((key, index) => (
        <Fragment key={index}>
          {index > 0 && " then "}
          <kbd>{keyNames[key] ?? key}</kbd>
        </Fragment>
      ))}
    </span>
  );
}

export function Keyboard() {
  const dialog = useRef<HTMLDialogElement>(null);
  const shortcuts = useRegisteredShortcuts();
  useKeyboard();
  useShortcuts([{ id: "shortcuts", group: "Shortcuts", label: "Show the keyboard shortcuts", keys: ["?"], run: () => dialog.current?.showModal() }]);

  const hinted = groups.filter((group) => group !== "Shortcuts" && shortcuts.some((shortcut) => shortcut.group === group));

  return (
    <>
      {hinted.length > 0 && (
        <aside className="hints" aria-label="Keyboard shortcuts">
          <ul>
            {hinted.map((group) => (
              <li key={group}>
                {shortcuts
                  .filter((shortcut) => shortcut.group === group)
                  .map((shortcut) => (
                    <KeyCaps key={shortcut.id} sequence={shortcut.keys[0]} />
                  ))}{" "}
                {group}
              </li>
            ))}
          </ul>
          <button type="button" className="secondary" onClick={() => dialog.current?.showModal()}>
            <kbd>?</kbd> All shortcuts
          </button>
        </aside>
      )}
      <dialog ref={dialog} className="shortcuts" aria-labelledby="shortcuts-title" {...({ closedby: "any" } as object)}>
        <form method="dialog" className="dialog-head">
          <h1 id="shortcuts-title">Keyboard shortcuts</h1>
          <button type="submit" className="secondary">
            Close
          </button>
        </form>
        <p className="muted">
          Single keys work anywhere on the page except while you type in a field. A capital letter means hold <kbd>Shift</kbd>. <kbd>Esc</kbd> closes
          this list.
        </p>
        <dl className="shortcut-list">
          {shortcuts.map((shortcut) => (
            <div key={shortcut.id}>
              <dt>{shortcut.label}</dt>
              <dd>
                {shortcut.keys.map((sequence, index) => (
                  <Fragment key={sequence}>
                    {index > 0 && " or "}
                    <KeyCaps sequence={sequence} />
                  </Fragment>
                ))}
              </dd>
            </div>
          ))}
        </dl>
      </dialog>
    </>
  );
}
