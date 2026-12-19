package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

const BaseUsage = "base set [--json] <ref>"

func Base(args []string) int {
	if len(args) == 0 {
		return usageError("base", BaseUsage, "missing the subcommand `set`")
	}
	if args[0] != "set" {
		return usageError("base", BaseUsage, fmt.Sprintf("unknown subcommand %q, the only one is `set`", args[0]))
	}
	flags := newFlags("base set")
	asJSON := flags.Bool("json", false, "")
	if err := flags.Parse(args[1:]); err != nil {
		return usageError("base", BaseUsage, err.Error())
	}
	if flags.NArg() == 0 {
		return usageError("base", BaseUsage, "missing <ref>")
	}
	if flags.NArg() > 1 {
		return usageError("base", BaseUsage, fmt.Sprintf("takes one <ref>, got %d arguments", flags.NArg()))
	}

	ws, err := openWorkspace()
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile base set: %v\n", err)
		return 1
	}
	session, inSession, err := ws.session()
	if err == nil && !inSession {
		err = errors.New("this directory is not a stile session worktree: run it from the worktree path the web UI shows")
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile base set: %v\n", err)
		return 1
	}

	updated, err := ws.info.SetBase(ws.project.ID, session.ID, flags.Arg(0))
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile base set: %v\n", err)
		return 1
	}

	if *asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(updated); err != nil {
			fmt.Fprintf(os.Stderr, "stile base set: %v\n", err)
			return 1
		}
		return 0
	}
	fmt.Printf("session: %s\n", updated.ID)
	if updated.BaseCommit == session.BaseCommit {
		fmt.Printf("base:    %s (unchanged)\n", updated.BaseCommit)
	} else {
		fmt.Printf("base:    %s (was %s)\n", updated.BaseCommit, session.BaseCommit)
	}
	return 0
}
