package main

import (
	"os"

	"stile/internal/cli"
	"stile/internal/commands"
	"stile/internal/manual"
)

func main() {
	app := &cli.CLI{
		Name:           "stile",
		Description:    "a review gate between a coding agent and a git repo",
		DefaultCommand: "open",
		Overview:       manual.Overview(),
		Page:           manual.Page,
		Commands: []cli.Command{
			{Name: "work", Usage: commands.WorkUsage, Who: "agent", Summary: "tell the page you started or stopped working (every turn)", Run: commands.Work},
			{Name: "status", Usage: commands.StatusUsage, Who: "agent", Summary: "project and session here (every turn)", Run: commands.Status},
			{Name: "handover", Usage: commands.HandoverUsage, Who: "agent", Summary: "what was left here and what to do first (when status shows unfinished)", Run: commands.Handover},
			{Name: "brief", Usage: commands.BriefUsage, Who: "agent", Summary: "say what the human asked for and why (first turn, and when the plan changes)", Run: commands.Brief},
			{Name: "hunks", Usage: commands.HunksUsage, Who: "agent", Summary: "list a commit's hunks and their ids (after each commit)", Run: commands.Hunks},
			{Name: "annotate", Usage: commands.AnnotateUsage, Who: "agent", Summary: "explain hunks: why, alternative, order (after each commit)", Run: commands.Annotate},
			{Name: "review", Usage: commands.ReviewUsage, Who: "agent", Summary: "read the human's review and close it (when status shows one pending)", Run: commands.Review},
			{Name: "sync", Usage: commands.SyncUsage, Who: "agent", Summary: "report the re-test (when status shows the branch was updated)", Run: commands.Sync},
			{Name: "base", Usage: commands.BaseUsage, Who: "agent", Summary: "move the session's base (when asked)", Run: commands.Base},
			{Name: "init", Usage: commands.InitUsage, Who: "either", Summary: "set stile up here (when asked)", Run: commands.Init},
			{Name: "doctor", Usage: commands.DoctorUsage, Who: "either", Summary: "check git and the environment", Run: commands.Doctor},
			{Name: "open", Usage: commands.OpenUsage, Who: "human", Summary: "open the review page in a browser", Run: commands.Open},
			{Name: "serve", Usage: commands.ServeUsage, Who: "internal", Summary: "run the daemon (started for you)", Run: commands.Serve},
		},
	}
	os.Exit(app.Run(os.Args[1:]))
}
