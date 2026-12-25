import { useNavigate, useRouter } from "@tanstack/react-router";
import { useState } from "react";
import { toast } from "./Announcer";
import { repairSession, removeSession, Session } from "./api";
import { Icon } from "./Icons";

export function DamageCard({ projectId, session }: { projectId: string; session: Session }) {
  const router = useRouter();
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function run(action: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : String(failure));
    }
    setBusy(false);
  }

  const repair = () =>
    run(async () => {
      await repairSession(projectId, session.id);
      await router.invalidate();
      toast("Session repaired");
      document.querySelector<HTMLElement>("main h1")?.focus();
    });

  const remove = () =>
    run(async () => {
      await removeSession(projectId, session.id);
      await navigate({ to: "/p/$projectId/sessions", params: { projectId } });
      await router.invalidate();
      toast("Session removed from the list");
    });

  return (
    <section className="damage" aria-labelledby="damage-title">
      <h2 id="damage-title">
        <Icon name="warning" />
        {session.damaged}
      </h2>
      {session.repair && (
        <div className="damage-choice">
          <p id="damage-repair">{session.repair}</p>
          <button type="button" aria-describedby="damage-repair" disabled={busy} onClick={repair}>
            Repair
          </button>
        </div>
      )}
      {session.remove && (
        <div className="damage-choice">
          <p id="damage-remove">{session.remove}</p>
          <button type="button" className="secondary" aria-describedby="damage-remove" disabled={busy} onClick={remove}>
            Remove
          </button>
        </div>
      )}
      {error && (
        <p className="alert" role="alert">
          {error}
        </p>
      )}
    </section>
  );
}
