package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"stile/internal/daemon"
)

const StatusUsage = "status [--json]"

type statusReport struct {
	Project        daemon.Project   `json:"project"`
	Session        *daemon.Session  `json:"session"`
	Activity       *daemon.Activity `json:"activity,omitempty"`
	Warning        string           `json:"warning,omitempty"`
	ReviewsPending []int            `json:"reviews_pending"`
}

func Status(args []string) int {
	flags := newFlags("status")
	asJSON := flags.Bool("json", false, "")
	if err := flags.Parse(args); err != nil {
		return usageError("status", StatusUsage, err.Error())
	}
	if flags.NArg() != 0 {
		return usageError("status", StatusUsage, fmt.Sprintf("takes no arguments, got %q", flags.Arg(0)))
	}

	ws, err := openWorkspace()
	if err != nil {
		return failure("status", err)
	}
	session, inSession, err := ws.session()
	if err != nil {
		return failure("status", err)
	}

	report := statusReport{Project: ws.project, ReviewsPending: []int{}}
	if inSession {
		report.Session = &session.Session
		report.Activity = &session.Activity
		if len(session.Activity.Agents) > 0 {
			report.Warning = otherAgentWarning(session.Activity, daemon.CurrentAgent())
		}
		reviews, err := ws.info.Reviews(ws.project.ID, session.ID)
		if err != nil {
			return failure("status", err)
		}
		report.ReviewsPending = pendingNumbers(reviews)
	}
	if *asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
			return failure("status", err)
		}
		return 0
	}

	fmt.Printf("project:  %s\n", ws.project.Name)
	fmt.Printf("id:       %s\n", ws.project.ID)
	fmt.Printf("path:     %s\n", ws.project.Path)
	if !inSession {
		fmt.Println("session:  none (this directory is not a stile session worktree)")
		return 0
	}
	fmt.Printf("session:  %s\n", session.ID)
	fmt.Printf("title:    %s\n", session.Title)
	fmt.Printf("branch:   %s\n", session.Branch)
	fmt.Printf("base:     %s\n", session.BaseCommit)
	fmt.Printf("worktree: %s\n", session.Worktree)
	if session.Brief == "" {
		fmt.Println("brief:    none yet (run stile brief \"<what the human asked for and why>\")")
	} else {
		fmt.Printf("brief:    %s\n", session.Brief)
	}
	if session.Activity.State == daemon.StateIdle {
		fmt.Printf("agent:    %s\n", session.Activity.State)
	} else {
		fmt.Printf("agent:    %s, last heard %s\n", session.Activity.State, session.Activity.LastSeen.Local().Format(time.DateTime))
	}
	if report.Warning != "" {
		fmt.Printf("warning:  %s\n", report.Warning)
	}
	if len(report.ReviewsPending) > 0 {
		fmt.Printf("reviews:  pending: %s (run stile review)\n", joinNumbers(report.ReviewsPending))
	}
	return 0
}
