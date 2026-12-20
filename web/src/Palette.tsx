import { useEffect, useId, useMemo, useRef, useState } from "react";
import { announce } from "./Announcer";
import { Icon } from "./Icons";
import { keyCaps } from "./keymap";
import { paletteGroups, searchItems, useRegisteredPaletteItems } from "./palette";

let openPalette = () => {};

export function showPalette() {
  openPalette();
}


export function Palette() {
  const dialog = useRef<HTMLDialogElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  const listId = useId();
  const items = useRegisteredPaletteItems();
  const [query, setQuery] = useState("");
  const [active, setActive] = useState(0);
  const results = useMemo(() => searchItems(items, query), [items, query]);
  const current = results[Math.min(active, results.length - 1)];

  useEffect(() => {
    openPalette = () => {
      if (document.querySelector("dialog:modal:not(.palette)")) return;
      setQuery("");
      setActive(0);
      dialog.current?.showModal();
      field.current?.focus();
    };
    // Ctrl or ⌘ + K opens the palette through the shared key handler, which ignores keys while a dialog is open, so the palette closes itself here.
    const element = dialog.current;
    function onKeyDown(event: KeyboardEvent) {
      if ((event.ctrlKey || event.metaKey) && !event.altKey && !event.shiftKey && event.key.toLowerCase() === "k") {
        event.preventDefault();
        element?.close();
      }
    }
    element?.addEventListener("keydown", onKeyDown);
    return () => {
      element?.removeEventListener("keydown", onKeyDown);
      openPalette = () => {};
    };
  }, []);

  useEffect(() => {
    if (!dialog.current?.open) return;
    announce(results.length === 0 ? "No results" : `${results.length} ${results.length === 1 ? "result" : "results"}`);
  }, [results.length, query]);

  useEffect(() => {
    list.current?.querySelector("[aria-selected=true]")?.scrollIntoView({ block: "nearest" });
  }, [active, results]);

  function choose(index: number) {
    const item = results[index];
    if (!item) return;
    dialog.current?.close();
    item.run();
  }

  function onKeyDown(event: React.KeyboardEvent) {
    if (event.key === "ArrowDown") {
      event.preventDefault();
      setActive((index) => (results.length === 0 ? 0 : (index + 1) % results.length));
    } else if (event.key === "ArrowUp") {
      event.preventDefault();
      setActive((index) => (results.length === 0 ? 0 : (index - 1 + results.length) % results.length));
    } else if (event.key === "Enter") {
      event.preventDefault();
      choose(Math.min(active, results.length - 1));
    }
  }

  const grouped = paletteGroups
    .map((group) => ({ group, entries: results.map((item, index) => ({ item, index })).filter((entry) => entry.item.group === group) }))
    .filter((section) => section.entries.length > 0);

  return (
    <dialog ref={dialog} className="palette" aria-label="Search" {...({ closedby: "any" } as object)}>
      <div className="palette-field">
        <Icon name="search" />
        <input
          ref={field}
          type="text"
          role="combobox"
          aria-expanded="true"
          aria-controls={listId}
          aria-activedescendant={current ? `${listId}-${results.indexOf(current)}` : undefined}
          aria-autocomplete="list"
          aria-label="Search sessions, commits, files and actions"
          placeholder="Search sessions, commits, files, actions"
          autoComplete="off"
          spellCheck={false}
          value={query}
          onChange={(event) => {
            setQuery(event.target.value);
            setActive(0);
          }}
          onKeyDown={onKeyDown}
        />
        <kbd>Esc</kbd>
      </div>
      <div className="palette-list" role="listbox" id={listId} aria-label="Results" ref={list}>
        {grouped.map((section) => (
          <div key={section.group} role="group" aria-label={section.group} className="palette-group">
            <div className="palette-group-label" aria-hidden="true">
              {section.group}
            </div>
            {section.entries.map(({ item, index }) => (
              <div
                key={item.id}
                id={`${listId}-${index}`}
                role="option"
                aria-selected={index === Math.min(active, results.length - 1)}
                className="palette-option"
                onMouseMove={() => active !== index && setActive(index)}
                onClick={() => choose(index)}
              >
                <span className="palette-icon">
                  <Icon name={item.icon ?? "enter"} size={16} />
                </span>
                <span className="palette-label">{item.label}</span>
                {item.detail && <span className="palette-detail">{item.detail}</span>}
                {item.keys && (
                  <span className="palette-keys" aria-hidden="true">
                    {keyCaps(item.keys).flat().map((key, index) => (
                      <kbd key={index}>{key}</kbd>
                    ))}
                  </span>
                )}
                <span className="palette-enter" aria-hidden="true">
                  <Icon name="enter" size={14} />
                </span>
              </div>
            ))}
          </div>
        ))}
        {results.length === 0 && (
          <p className="palette-empty" role="presentation">
            Nothing matches <q>{query}</q>
          </p>
        )}
      </div>
      <p className="palette-foot" aria-hidden="true">
        <span>
          <kbd>↑</kbd> <kbd>↓</kbd> move
        </span>
        <span>
          <kbd>Enter</kbd> open
        </span>
        <span>
          <kbd>Esc</kbd> close
        </span>
      </p>
    </dialog>
  );
}
