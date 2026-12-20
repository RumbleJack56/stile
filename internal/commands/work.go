package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"stile/internal/daemon"
)

const WorkUsage = "work start [--note <text>] [--json] | work done [--json]"

const (
	workStart = "start"
	workDone  = "done"
)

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
	activity, err := ws.info.SetActivity(ws.project.ID, session.ID, state, *note)
	if err != nil {
		return failure("work "+args[0], err)
	}
	return printActivity(activity, *asJSON)
}

func printActivity(activity daemon.Activity, asJSON bool) int {
	if asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(activity); err != nil {
			return failure("work", err)
		}
		return 0
	}
	fmt.Printf("state:   %s\n", activity.State)
	if activity.Note != "" {
		fmt.Printf("note:    %s\n", strings.TrimSpace(activity.Note))
	}
	return 0
}
