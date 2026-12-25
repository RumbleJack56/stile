import { useActivity } from "./activity";
import { Session } from "./api";
import { CopyButton } from "./CopyButton";
import { Icon } from "./Icons";
import { Popover } from "./Popover";
import { agentKey, usePref } from "./prefs";
import { Segmented } from "./Segmented";

const agents = [
  { id: "claude", command: "claude" },
  { id: "agy", command: "agy" },
  { id: "pi", command: "pi" },
  { id: "omp", command: "omp" },
] as const;

type AgentId = (typeof agents)[number]["id"];

const chatIdPattern = /^[A-Za-z0-9][\w-]*$/;

function quoted(path: string): string {
  return `'${path.replaceAll("'", "'\\''")}'`;
}

export function startCommand(worktree: string, agent: AgentId): string {
  const command = agents.find((entry) => entry.id === agent)?.command ?? agent;
  return `cd ${quoted(worktree)} && ${command}`;
}

function freshCommand(worktree: string): string {
  return `${startCommand(worktree, "claude")} "Using Stile, continue the work in this session."`;
}

export function useStartCommand(projectId: string, session: Session | null): string {
  const [agent] = usePref<AgentId>(agentKey, "claude");
  const activity = useActivity(projectId, session?.id ?? "", session?.activity ?? { state: "idle" });
  const worktree = session?.worktree ?? "";
  return activity.state === "stopped" ? freshCommand(worktree) : startCommand(worktree, agent);
}

function Command({ text }: { text: string }) {
  return (
    <div className="command">
      <Icon name="terminal" size={16} />
      <code className="command-text">{text}</code>
      <CopyButton text={text} label="Copy" />
    </div>
  );
}

function StartCommand({ worktree }: { worktree: string }) {
  const [agent, setAgent] = usePref<AgentId>(agentKey, "claude");
  return (
    <div className="start-body">
      <Segmented name="agent" legend="Agent to start" value={agent} onChange={setAgent} options={agents.map((entry) => ({ value: entry.id, label: entry.id }))} />
      <Command text={startCommand(worktree, agent)} />
    </div>
  );
}

export function GetStarted({ worktree }: { worktree: string }) {
  return (
    <div className="get-started">
      <h2>Start an agent in this session</h2>
      <p className="muted">It works in its own worktree and branch. Its commits show up here as it makes them.</p>
      <StartCommand worktree={worktree} />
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
          <Command text={`${startCommand(worktree, "claude")} --resume ${quoted(chat)}`} />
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
          <StartCommand worktree={session.worktree} />
        </>
      )}
    </Popover>
  );
}
