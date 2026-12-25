import { useActivity } from "./activity";
import { Session } from "./api";
import { CopyButton } from "./CopyButton";
import { Icon } from "./Icons";
import { Popover } from "./Popover";

const chatIdPattern = /^[A-Za-z0-9][\w-]*$/;

function quoted(path: string): string {
  return `'${path.replaceAll("'", "'\\''")}'`;
}

function startCommand(worktree: string): string {
  return `cd ${quoted(worktree)} && claude`;
}

function freshCommand(worktree: string): string {
  return `${startCommand(worktree)} "Using Stile, continue the work in this session."`;
}

export function useStartCommand(projectId: string, session: Session | null): string {
  const activity = useActivity(projectId, session?.id ?? "", session?.activity ?? { state: "idle" });
  const worktree = session?.worktree ?? "";
  return activity.state === "stopped" ? freshCommand(worktree) : startCommand(worktree);
}

export function Command({ text, primary }: { text: string; primary?: boolean }) {
  return (
    <div className="command">
      <Icon name="terminal" size={16} />
      <code className="command-text">{text}</code>
      <CopyButton text={text} label="Copy" primary={primary} />
    </div>
  );
}

export function GetStarted({ worktree }: { worktree: string }) {
  return (
    <div className="get-started">
      <h2>Start an agent in this session</h2>
      <p className="muted">Run this in a terminal, then tell the agent the task. Nothing reaches your branch until you press Apply.</p>
      <Command text={startCommand(worktree)} primary />
    </div>
  );
}

function ContinueCommands({ worktree, chat }: { worktree: string; chat?: string }) {
  return (
    <>
      <figure className="continue-choice">
        <figcaption>
          <strong>Start fresh.</strong> A new agent reads the handover and goes on from there.
        </figcaption>
        <Command text={freshCommand(worktree)} />
      </figure>
      {chat && chatIdPattern.test(chat) && (
        <figure className="continue-choice">
          <figcaption>
            <strong>Continue the same chat.</strong> It remembers everything, but reads the whole chat again, which can cost more.
          </figcaption>
          <Command text={`${startCommand(worktree)} --resume ${quoted(chat)}`} />
        </figure>
      )}
    </>
  );
}

export function StartAgentButton({ projectId, session }: { projectId: string; session: Session }) {
  const activity = useActivity(projectId, session.id, session.activity);
  const stopped = activity.state === "stopped";
  return (
    <Popover key={String(stopped)} icon="terminal" label={stopped ? "Continue" : "Start an agent"} showLabel={stopped} className="start-pop">
      {stopped ? (
        <ContinueCommands worktree={session.worktree} chat={activity.agents?.at(-1)?.chat} />
      ) : (
        <>
          <p className="pop-title">Start an agent</p>
          <Command text={startCommand(session.worktree)} />
        </>
      )}
    </Popover>
  );
}
