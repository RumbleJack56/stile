import { FileChange } from "./api";
import { AcceptButton, FilePath } from "./HunkView";

export function FileChanges({ changes, onAccept }: { changes: FileChange[]; onAccept?: (change: FileChange) => void }) {
  return (
    <section className="file-changes" aria-labelledby="file-changes-title">
      <h3 id="file-changes-title">File changes</h3>
      <ul className="hunk-stack">
        {changes.map((change) => (
          <li key={change.id} className={`hunk${change.accepted ? " accepted" : ""}`} data-change={change.id}>
            <div className="hunk-card hunk-head">
              <p className="hunk-title">
                <FilePath file={change.file} />
                <span className="muted">{change.reason}</span>
                {change.changed_by_update && <span className="status-warn hunk-changed">changed by update</span>}
              </p>
              {onAccept && <AcceptButton what="file change" accepted={change.accepted} onAccept={() => onAccept(change)} />}
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}
