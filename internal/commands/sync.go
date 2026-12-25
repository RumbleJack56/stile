package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const SyncUsage = "sync --continue [--json] | sync done --summary <text> [--json]"

func printSync(steps []string) {
	for index, step := range steps {
		label := ""
		if index == 0 {
			label = "sync:"
		}
		fmt.Printf("%-10s%s\n", label, step)
	}
}

func continueSync(args []string) int {
	flags := newFlags("sync --continue")
	asJSON := flags.Bool("json", false, "")
	if err := flags.Parse(args); err != nil {
		return usageError("sync", SyncUsage, err.Error())
	}
	if flags.NArg() != 0 {
		return usageError("sync", SyncUsage, fmt.Sprintf("sync --continue takes no arguments, got %q", flags.Arg(0)))
	}

	ws, err := openWorkspace()
	if err != nil {
		return failure("sync", err)
	}
	session, err := ws.sessionHere()
	if err != nil {
		return failure("sync", err)
	}
	found, err := ws.info.SyncContinue(ws.project.ID, session.ID)
	if err != nil {
		return failure("sync", err)
	}
	if *asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(found); err != nil {
			return failure("sync", err)
		}
		return 0
	}
	printSync(found.Steps)
	return 0
}

func Sync(args []string) int {
	if len(args) == 0 {
		return usageError("sync", SyncUsage, "missing `--continue` or the subcommand `done`")
	}
	if args[0] == "--continue" {
		return continueSync(args[1:])
	}
	if args[0] != "done" {
		return usageError("sync", SyncUsage, fmt.Sprintf("unknown argument %q, use `--continue` or `done`", args[0]))
	}
	flags := newFlags("sync done")
	asJSON := flags.Bool("json", false, "")
	summary := flags.String("summary", "", "")
	if err := flags.Parse(args[1:]); err != nil {
		return usageError("sync", SyncUsage, err.Error())
	}
	switch {
	case flags.NArg() != 0:
		return usageError("sync", SyncUsage, fmt.Sprintf("sync done takes no arguments, got %q", flags.Arg(0)))
	case strings.TrimSpace(*summary) == "":
		return usageError("sync", SyncUsage, "missing --summary: say what you ran and what happened")
	}

	ws, err := openWorkspace()
	if err != nil {
		return failure("sync done", err)
	}
	session, err := ws.sessionHere()
	if err != nil {
		return failure("sync done", err)
	}
	report, err := ws.info.SyncDone(ws.project.ID, session.ID, *summary)
	if err != nil {
		return failure("sync done", err)
	}
	if *asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
			return failure("sync done", err)
		}
		return 0
	}
	fmt.Printf("sync:    re-test reported\nsummary: %s\n", report.Summary)
	return 0
}
