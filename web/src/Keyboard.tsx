import { Fragment, useEffect, useRef } from "react";
import { useKeyboard, useRegisteredShortcuts, useShortcuts } from "./keys";
import { keyCaps } from "./keymap";
import { showPalette } from "./Palette";

let openShortcuts = () => {};

export function showShortcuts() {
  openShortcuts();
}

function KeyCaps({ sequence }: { sequence: string }) {
  return (
    <span className="keycaps">
      {keyCaps(sequence).map((chord, index) => (
        <Fragment key={index}>
          {index > 0 && " then "}
          {chord.map((key) => (
            <kbd key={key}>{key}</kbd>
          ))}
        </Fragment>
      ))}
    </span>
  );
}

export function Keyboard() {
  const dialog = useRef<HTMLDialogElement>(null);
  const shortcuts = useRegisteredShortcuts();
  useKeyboard();
  useEffect(() => {
    openShortcuts = () => dialog.current?.showModal();
    return () => {
      openShortcuts = () => {};
    };
  }, []);
  useShortcuts([
    { id: "search", run: showPalette },
    { id: "shortcuts", run: showShortcuts },
  ]);

  return (
    <>
      <dialog ref={dialog} className="shortcuts" aria-labelledby="shortcuts-title" {...({ closedby: "any" } as object)}>
        <form method="dialog" className="dialog-head">
          <h1 id="shortcuts-title">Keyboard shortcuts</h1>
          <button type="submit" className="secondary">
            Close
          </button>
        </form>
        <p className="muted">
          Single keys work anywhere on the page except while you type in a field; Ctrl or ⌘ chords work in fields too. A capital letter means hold <kbd>Shift</kbd>. <kbd>Esc</kbd> closes
          this list. Change any key in Settings.
        </p>
        <dl className="shortcut-list">
          {shortcuts.map((shortcut) => (
            <div key={shortcut.id}>
              <dt>{shortcut.label}</dt>
              <dd>
                <KeyCaps sequence={shortcut.keys} />
              </dd>
            </div>
          ))}
        </dl>
      </dialog>
    </>
  );
}
