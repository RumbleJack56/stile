import { useRouter } from "@tanstack/react-router";
import { useId, useState } from "react";
import { toast } from "./Announcer";
import { Behind, bringUpToDate } from "./api";
import { focusOverview } from "./Page";

export function BringUp({ projectId, sessionId, behind, onFailure }: { projectId: string; sessionId: string; behind: Behind; onFailure: (failure?: Error) => void }) {
  const router = useRouter();
  const noteId = useId();
  const [busy, setBusy] = useState(false);

  async function run() {
    setBusy(true);
    onFailure(undefined);
    try {
      await bringUpToDate(projectId, sessionId, { tip: behind.tip, branch: behind.branch, head: behind.head });
      await router.invalidate();
      toast(behind.conflicts ? "Waiting for the agent" : `Up to date with ${behind.branch}`);
      focusOverview();
    } catch (caught) {
      onFailure(caught as Error);
      await router.invalidate();
    }
    setBusy(false);
  }

  const note = behind.blocker ?? (behind.conflicts && `The agent resolves the files. ${behind.branch} is not touched.`);
  return (
    <>
      <button type="button" className="secondary small" onClick={(event) => event.detail < 2 && run()} disabled={busy || Boolean(behind.blocker)} aria-describedby={note ? noteId : undefined}>
        {busy ? "Updating…" : "Bring up to date"}
      </button>
      {note && (
        <p className="muted" id={noteId}>
          {note}
        </p>
      )}
    </>
  );
}
