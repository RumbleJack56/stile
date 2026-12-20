import { CopyButton } from "./CopyButton";
import { Icon } from "./Icons";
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

export function GetStarted({ worktree, started }: { worktree: string; started: boolean }) {
  const [agent, setAgent] = usePref<AgentId>(agentKey, "claude");
  const command = startCommand(worktree, agent);

  return (
    <details className="get-started" open={!started}>
      <summary>
        <h2>Get started with</h2>
        <span className="get-started-agent">{agent}</span>
        <Icon name="down" size={14} />
      </summary>
      <div className="get-started-body">
        <Segmented name="agent" legend="Agent to start" value={agent} onChange={setAgent} options={agents.map((entry) => ({ value: entry.id, label: entry.id }))} />
        <div className="command">
          <Icon name="terminal" size={16} />
          <code className="command-text">{command}</code>
          <CopyButton text={command} label="Copy command" />
        </div>
      </div>
    </details>
  );
}
