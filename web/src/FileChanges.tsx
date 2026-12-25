import { FileChange } from "./api";
import { AcceptButton, FilePath } from "./HunkView";

export function FileChanges({ changes, onAccept, onFocus }: { changes: FileChange[]; onAccept?: (change: FileChange) => void; onFocus: (change: FileChange) => void }) {
  return (
    <section className="file-changes" aria-labelledby="file-changes-title">
      <h3 id="file-changes-title">File changes</h3>
      <ul className="hunk-stack">
        {changes.map((change) => (
          <li key={change.id} className={`hunk${change.accepted ? " accepted" : ""}`} data-change={change.id} onFocus={() => onFocus(change)}>
            <div className="hunk-card hunk-head">
              <p className="hunk-title">
                <FilePath file={change.file} />
                <span className="muted">{change.reason}</span>
              </p>
              {onAccept && <AcceptButton what="file change" accepted={change.accepted} onAccept={() => onAccept(change)} />}
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}
