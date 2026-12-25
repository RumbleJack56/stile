package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const SyncUsage = "sync done --summary <text> [--json]"

func Sync(args []string) int {
	if len(args) == 0 {
		return usageError("sync", SyncUsage, "missing the subcommand `done`")
	}
	if args[0] != "done" {
		return usageError("sync", SyncUsage, fmt.Sprintf("unknown subcommand %q, the only one is `done`", args[0]))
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
