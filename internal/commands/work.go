package commands

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"stile/internal/daemon"
	"stile/internal/gitdeps"
)

const WorkUsage = "work start [--note <text>] [--json] | work done [--json]"

const (
	workStart = "start"
	workDone  = "done"
)

type stoppedAgent struct {
	Note     string `json:"note,omitempty"`
	ChatLog  string `json:"chat_log,omitempty"`
	Snapshot string `json:"snapshot,omitempty"`
}

type workReport struct {
	daemon.Activity
	Warning string        `json:"warning,omitempty"`
	Stopped *stoppedAgent `json:"stopped,omitempty"`
}

func Work(args []string) int {
	if len(args) == 0 {
		return usageError("work", WorkUsage, "missing the subcommand `start` or `done`")
	}
	var state string
	switch args[0] {
	case workStart:
		state = daemon.StateWorking
	case workDone:
		state = daemon.StateIdle
	default:
		return usageError("work", WorkUsage, fmt.Sprintf("unknown subcommand %q, use `start` or `done`", args[0]))
	}

	flags := newFlags("work " + args[0])
	asJSON := flags.Bool("json", false, "")
	note := flags.String("note", "", "")
	if err := flags.Parse(args[1:]); err != nil {
		return usageError("work", WorkUsage, err.Error())
	}
	switch {
	case flags.NArg() != 0:
		return usageError("work", WorkUsage, fmt.Sprintf("work %s takes no arguments, got %q", args[0], flags.Arg(0)))
	case args[0] == workDone && *note != "":
		return usageError("work", WorkUsage, "work done takes no --note")
	}

	ws, err := openWorkspace()
	if err != nil {
		return failure("work "+args[0], err)
	}
	session, err := ws.sessionHere()
	if err != nil {
		return failure("work "+args[0], err)
	}
	agent := daemon.CurrentAgent()
	activity, err := ws.info.SetActivity(ws.project.ID, session.ID, state, *note, agent)
	if err != nil {
		return failure("work "+args[0], err)
	}
	report := workReport{Activity: activity}
	if state == daemon.StateWorking {
		report.Warning = otherAgentWarning(activity, agent)
		if session.Activity.LeftByAnother(agent) {
			report.Stopped = &stoppedAgent{Note: session.Activity.Note, ChatLog: stoppedChatLog(session.Activity)}
			if ref := daemon.CrashRef(session.ID); gitdeps.RefExists(ws.repoRoot, ref) {
				report.Stopped.Snapshot = ref
			}
		}
	}
	return report.print(state, *asJSON)
}

func (r workReport) print(requested string, asJSON bool) int {
	if asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(r); err != nil {
			return failure("work", err)
		}
		return 0
	}
	switch {
	case r.State == daemon.StateStopped:
		fmt.Println("state:   stopped (you are done, another agent ended without finishing)")
		return 0
	case r.State != requested:
		fmt.Printf("state:   %s (you are done, another agent is not)\n", r.State)
		return 0
	}
	fmt.Printf("state:   %s\n", r.State)
	if r.Note != "" {
		fmt.Printf("note:    %s\n", strings.TrimSpace(r.Note))
	}
	if r.Warning != "" {
		fmt.Printf("warning: %s\n", r.Warning)
	}
	if r.Stopped != nil {
		fmt.Printf("stopped: an agent ended here before you, run stile handover. Its note: %s\n", cmp.Or(r.Stopped.Note, "none"))
		if r.Stopped.ChatLog != "" {
			printChatLog(r.Stopped.ChatLog)
		}
		if r.Stopped.Snapshot != "" {
			printSnapshot(r.Stopped.Snapshot)
		}
	}
	return 0
}

func otherAgentWarning(activity daemon.Activity, agent daemon.Agent) string {
	others := activity.OthersWorking(agent)
	if len(others) == 0 {
		return ""
	}
	return fmt.Sprintf("another agent is live in this session since %s, and you would overwrite each other's files. Ask the human before editing, unless they already allowed two agents here.", others[0].Since.Local().Format(time.DateTime))
}
