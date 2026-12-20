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

function quoted(path: string): string {
  return `'${path.replaceAll("'", "'\\''")}'`;
}

export function startCommand(worktree: string, agent: AgentId): string {
  const command = agents.find((entry) => entry.id === agent)?.command ?? agent;
  return `cd ${quoted(worktree)} && ${command}`;
}

export function useStartCommand(worktree: string): string {
  const [agent] = usePref<AgentId>(agentKey, "claude");
  return startCommand(worktree, agent);
}

function StartCommand({ worktree }: { worktree: string }) {
  const [agent, setAgent] = usePref<AgentId>(agentKey, "claude");
  const command = startCommand(worktree, agent);
  return (
    <div className="start-body">
      <Segmented name="agent" legend="Agent to start" value={agent} onChange={setAgent} options={agents.map((entry) => ({ value: entry.id, label: entry.id }))} />
      <div className="command">
        <Icon name="terminal" size={16} />
        <code className="command-text">{command}</code>
        <CopyButton text={command} label="Copy" />
      </div>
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

export function StartAgentButton({ worktree }: { worktree: string }) {
  return (
    <Popover icon="terminal" label="Start an agent" className="start-pop">
      <p className="pop-title">Start an agent</p>
      <StartCommand worktree={worktree} />
    </Popover>
  );
}
