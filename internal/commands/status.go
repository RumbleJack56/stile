package commands

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"stile/internal/daemon"
	"stile/internal/gitdeps"
)

const StatusUsage = "status [--json]"

type statusReport struct {
	Project        daemon.Project   `json:"project"`
	Session        *daemon.Session  `json:"session"`
	Activity       *daemon.Activity `json:"activity,omitempty"`
	Warning        string           `json:"warning,omitempty"`
	Unfinished     bool             `json:"unfinished,omitempty"`
	ReviewsPending []int            `json:"reviews_pending"`
	Siblings       []daemon.Sibling `json:"siblings,omitempty"`
	Sync           *daemon.Sync     `json:"sync,omitempty"`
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
		var agent daemon.Agent
		if len(session.Activity.Agents) > 0 {
			agent = daemon.CurrentAgent()
			report.Warning = otherAgentWarning(session.Activity, agent)
		}
		if report.Unfinished, err = isUnfinished(session, agent); err != nil {
			return failure("status", err)
		}
		reviews, err := ws.info.Reviews(ws.project.ID, session.ID)
		if err != nil {
			return failure("status", err)
		}
		report.ReviewsPending = pendingNumbers(reviews)
		var checking sync.WaitGroup
		var syncErr error
		checking.Go(func() { report.Sync, syncErr = ws.info.Standing(ws.project.ID, session.ID) })
		report.Siblings, err = ws.info.Siblings(ws.project.ID, session.ID)
		checking.Wait()
		if err := cmp.Or(err, syncErr); err != nil {
			return failure("status", err)
		}
		if report.Sync != nil && report.Sync.State == "syncing" {
			report.Unfinished = report.Unfinished && session.Activity.LeftByAnother(agent)
		}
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
	printAgentState(session.Activity)
	if report.Warning != "" {
		fmt.Printf("warning:  %s\n", report.Warning)
	}
	if report.Unfinished {
		fmt.Println("unfinished: work was left here (run stile handover)")
	}
	if report.Sync != nil && report.Sync.State == "untested" {
		printUntested(*report.Sync)
	}
	if report.Sync != nil && report.Sync.State == "syncing" {
		printSync(report.Sync.Steps)
	}
	if len(report.ReviewsPending) > 0 {
		fmt.Printf("reviews:  pending: %s (run stile review)\n", joinNumbers(report.ReviewsPending))
	}
	if report.Sync != nil && report.Sync.State == "needed" {
		fmt.Printf("sync:     %s: conflicts with %s in %s\n", report.Sync.State, report.Sync.Branch, strings.Join(report.Sync.Files, ", "))
	}
	for _, sibling := range report.Siblings {
		printSibling(sibling)
	}
	return 0
}

const filesShown = 20

func shownFiles(files []string) string {
	if len(files) > filesShown {
		return fmt.Sprintf("%s and %d more (all in --json)", strings.Join(files[:filesShown], ", "), len(files)-filesShown)
	}
	return strings.Join(files, ", ")
}

func printUntested(sync daemon.Sync) {
	fmt.Printf("sync:     this branch was updated onto %s and is not re-tested. These files changed under you: %s. Read them again, run the tests, then run stile sync done --summary \"<what you ran>\"\n", sync.Branch, shownFiles(sync.Files))
}

func printSibling(sibling daemon.Sibling) {
	line := fmt.Sprintf("sibling:  %s (%s) %q changed %s", sibling.ID, sibling.State, sibling.Title, shownFiles(sibling.Changed))
	if len(sibling.Files) > 0 {
		line += "; so did you: " + strings.Join(sibling.Files, ", ")
	}
	if len(sibling.Conflicts) > 0 {
		line += "; would conflict in " + strings.Join(sibling.Conflicts, ", ")
	}
	unchecked := slices.DeleteFunc(slices.Clone(sibling.Uncommitted), func(file string) bool { return slices.Contains(sibling.Conflicts, file) })
	if len(unchecked) > 0 {
		line += "; not committed, so not checked: " + strings.Join(unchecked, ", ")
	}
	fmt.Println(line)
}

func printAgentState(activity daemon.Activity) {
	if activity.LastSeen.IsZero() {
		fmt.Printf("agent:    %s\n", activity.State)
		return
	}
	fmt.Printf("agent:    %s, last heard %s\n", activity.State, activity.LastSeen.Local().Format(time.DateTime))
}

func isUnfinished(session daemon.SessionListItem, agent daemon.Agent) (bool, error) {
	if session.Activity.State == daemon.StateWorking && len(session.Activity.Agents) > 0 {
		return false, nil
	}
	if session.Activity.LeftByAnother(agent) {
		return true, nil
	}
	uncommitted, err := gitdeps.HasUncommittedEdits(session.Worktree)
	if err != nil || uncommitted {
		return uncommitted, err
	}
	operation, err := gitdeps.OperationOrBisect(session.Worktree)
	return operation != "", err
}
