package commands

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"stile/internal/daemon"
	"stile/internal/gitdeps"
)

type statusReport struct {
	Project daemon.Project `json:"project"`
}

func Status(args []string) int {
	flags := flag.NewFlagSet("status", flag.ContinueOnError)
	asJSON := flags.Bool("json", false, "print the status as JSON")
	if err := flags.Parse(args); err != nil {
		return 2
	}

	project, err := currentProject()
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile status: %v\n", err)
		return 1
	}

	report := statusReport{Project: project}
	if *asJSON {
		if err := json.NewEncoder(os.Stdout).Encode(report); err != nil {
			fmt.Fprintf(os.Stderr, "stile status: %v\n", err)
			return 1
		}
		return 0
	}
	fmt.Printf("project: %s\n", project.Name)
	fmt.Printf("id:      %s\n", project.ID)
	fmt.Printf("path:    %s\n", project.Path)
	return 0
}

func currentProject() (daemon.Project, error) {
	repoRoot, err := gitdeps.FindRepoRoot()
	if err != nil {
		return daemon.Project{}, errors.New("not inside a git repo: start from your project directory")
	}

	projectID, err := gitdeps.ReadProjectID(repoRoot)
	if err != nil {
		return daemon.Project{}, err
	}
	if projectID == "" {
		return daemon.Project{}, errors.New("this repo has no stile project yet: ask the human to run `stile open`")
	}

	info, err := daemon.Find()
	if errors.Is(err, daemon.ErrNotRunning) {
		return daemon.Project{}, errors.New("the stile daemon is not running: ask the human to run `stile open`")
	}
	if err != nil {
		return daemon.Project{}, err
	}

	project, err := info.Project(projectID)
	if errors.Is(err, daemon.ErrProjectNotFound) {
		return daemon.Project{}, errors.New("this project is not registered with the stile daemon: ask the human to run `stile open`")
	}
	if err != nil {
		return daemon.Project{}, err
	}
	return project, nil
}
