import { useId } from "react";
import { Project } from "./api";
import { CopyButton } from "./CopyButton";
import { KeyBindings } from "./KeyBindings";
import { Page, PageHeading, useDocumentTitle } from "./Page";
import { modifierName } from "./keymap";
import { changeCodeFont, changeMotion, changeTheme, clearPref, codeFontKey, Motion, motionKey, panelWidthKey, railWidthKey, Theme, themeKey, usePref } from "./prefs";
import { Segmented } from "./Segmented";

export function Settings({ project }: { project: Project }) {
  useDocumentTitle(`Settings | ${project.name} - Stile`);
  const themeId = useId();
  const motionId = useId();
  const fontId = useId();
  const fontInputId = useId();
  const [codeFont] = usePref<string>(codeFontKey, "");
  const [theme] = usePref<Theme>(themeKey, "system");
  const [motion] = usePref<Motion>(motionKey, "system");
  const modifier = modifierName();

  return (
    <Page narrow>
      <section className="settings">
        <PageHeading>Settings</PageHeading>
        <p className="muted lead">These live in this browser. Nothing here changes your repo or your agent.</p>

        <div className="setting" role="group" aria-labelledby={themeId}>
          <div>
            <h2 id={themeId}>Theme</h2>
            <p className="muted">Follow your system, or pick one.</p>
          </div>
          <Segmented
            name="theme"
            legend="Theme"
            value={theme}
            onChange={changeTheme}
            options={[
              { value: "system", label: "System", icon: "monitor" },
              { value: "light", label: "Light", icon: "sun" },
              { value: "dark", label: "Dark", icon: "moon" },
            ]}
          />
        </div>

        <div className="setting" role="group" aria-labelledby={motionId}>
          <div>
            <h2 id={motionId}>Motion</h2>
            <p className="muted">Stile animates small changes. Choose Reduce motion to turn them off here, whatever your system says.</p>
          </div>
          <Segmented
            name="motion"
            legend="Motion"
            value={motion}
            onChange={changeMotion}
            options={[
              { value: "system", label: "Follow system" },
              { value: "reduced", label: "Reduce motion" },
            ]}
          />
        </div>

        <div className="setting">
          <div>
            <h2>Layout</h2>
            <p className="muted">Drag the edge of a sidebar to resize it, or focus the edge and use the arrow keys. Double-click an edge to reset it.</p>
          </div>
          <div className="setting-actions">
            <button
              type="button"
              className="secondary"
              onClick={() => {
                clearPref(railWidthKey);
                clearPref(panelWidthKey);
              }}
            >
              Reset sidebar sizes
            </button>
          </div>
        </div>

        <div className="setting">
          <div>
            <h2 id={fontId}>Code font</h2>
            <p className="muted">The name of a font installed on this computer, used for code, paths and ids. Leave it empty for the system default.</p>
          </div>
          <div className="setting-actions">
            <input
              id={fontInputId}
              className="text-input"
              type="text"
              value={codeFont}
              onChange={(event) => changeCodeFont(event.target.value)}
              placeholder="JetBrains Mono"
              spellCheck={false}
              autoComplete="off"
              aria-labelledby={fontId}
            />
          </div>
          <p className="code-preview" aria-hidden="true">
            <code>const answer = items.filter(isReady).length; // 0O 1lI</code>
          </p>
        </div>

        <div className="setting stack">
          <div>
            <h2>Keyboard</h2>
            <p className="muted">
              Single keys move through a review. <kbd>{modifier}</kbd> <kbd>K</kbd> searches, <kbd>{modifier}</kbd> <kbd>/</kbd> lists the keys for the page you are on and <kbd>{modifier}</kbd> <kbd>.</kbd> opens these settings; those three cannot be changed.
              Choose Change, press the new key (or two keys, like <kbd>g</kbd> <kbd>p</kbd>) and press Enter.
            </p>
          </div>
          <KeyBindings />
        </div>

        <div className="setting stack">
          <div>
            <h2>This project</h2>
            <p className="muted">The repo Stile opened.</p>
          </div>
          <dl className="details">
            <dt>Name</dt>
            <dd>{project.name}</dd>
            <dt>Path</dt>
            <dd className="with-action">
              <span>{project.path}</span>
              <CopyButton text={project.path} />
            </dd>
          </dl>
        </div>
      </section>
    </Page>
  );
}
