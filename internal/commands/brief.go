package commands

import (
	"encoding/json"
	"fmt"
	"os"

	"stile/internal/daemon"
)

const BriefUsage = "brief [--json] [<text>]"

func Brief(args []string) int {
	flags := newFlags("brief")
	asJSON := flags.Bool("json", false, "")
	if err := flags.Parse(args); err != nil {
		return usageError("brief", BriefUsage, err.Error())
	}
	if flags.NArg() > 1 {
		return usageError("brief", BriefUsage, fmt.Sprintf("takes the brief as one quoted argument, got %d arguments", flags.NArg()))
	}

	ws, err := openWorkspace()
	if err != nil {
		return failure("brief", err)
	}
	session, err := ws.sessionHere()
	if err != nil {
		return failure("brief", err)
	}
	if flags.NArg() == 1 {
		session.Session, err = ws.info.SetBrief(ws.project.ID, session.ID, flags.Arg(0))
		if err != nil {
			return failure("brief", err)
		}
	}
	return printBrief(session.Session, *asJSON)
}

func printBrief(session daemon.Session, asJSON bool) int {
	if asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(map[string]string{"brief": session.Brief}); err != nil {
			return failure("brief", err)
		}
		return 0
	}
	if session.Brief == "" {
		fmt.Println("brief:    none yet (write one: stile brief \"<what the human asked for and why>\")")
		return 0
	}
	fmt.Printf("brief:    %s\n", session.Brief)
	return 0
}
