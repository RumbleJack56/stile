import { useId } from "react";
import { Project } from "./api";
import { CopyButton } from "./CopyButton";
import { Icon } from "./Icons";
import { showShortcuts } from "./Keyboard";
import { Page, PageHeading, useDocumentTitle } from "./Page";
import { modifierName } from "./Palette";
import { changeMotion, changeTheme, clearPref, Motion, motionKey, panelWidthKey, railWidthKey, Theme, themeKey, usePref } from "./prefs";
import { Segmented } from "./Segmented";

export function Settings({ project }: { project: Project }) {
  useDocumentTitle(`Settings | ${project.name} - Stile`);
  const themeId = useId();
  const motionId = useId();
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
            <h2>Keyboard</h2>
            <p className="muted">
              Single keys move through a review. <kbd>{modifier}</kbd> <kbd>K</kbd> searches sessions, commits, files and actions.
            </p>
          </div>
          <div className="setting-actions">
            <button type="button" className="secondary" onClick={showShortcuts}>
              <Icon name="keyboard" size={16} />
              All shortcuts
            </button>
          </div>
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
