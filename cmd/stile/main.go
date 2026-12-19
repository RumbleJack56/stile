package main

import (
	"os"

	"stile/internal/cli"
	"stile/internal/commands"
)

func main() {
	app := &cli.CLI{
		Name:           "stile",
		Description:    "review gate between a coding agent and your repo",
		DefaultCommand: "open",
		Commands: []cli.Command{
			{Name: "init", Summary: "set up stile in the current git repo", Run: commands.Init},
			{Name: "open", Summary: "register the project and open the review UI", Run: commands.Open},
			{Name: "serve", Summary: "run the daemon in the foreground", Run: commands.Serve},
			{Name: "status", Summary: "show the stile project for the current repo", Run: commands.Status},
			{Name: "doctor", Summary: "check that your environment can run stile", Run: commands.Doctor},
		},
	}
	os.Exit(app.Run(os.Args[1:]))
}
