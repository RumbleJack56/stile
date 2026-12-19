package mcp

import (
	"context"
	"errors"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"stile/internal/daemon"
	"stile/internal/gitdeps"
)

const serverVersion = "dev"

type statusInput struct{}

type statusOutput struct {
	Project string `json:"project" jsonschema:"name of the stile project this repo belongs to"`
}

func Serve(ctx context.Context) error {
	server := sdk.NewServer(&sdk.Implementation{Name: serverName, Version: serverVersion}, nil)
	sdk.AddTool(server, &sdk.Tool{
		Name:        "get_status",
		Description: "Return the stile project this repo belongs to. Call it first on every turn.",
	}, getStatus)
	return server.Run(ctx, &sdk.StdioTransport{})
}

func getStatus(ctx context.Context, request *sdk.CallToolRequest, input statusInput) (*sdk.CallToolResult, statusOutput, error) {
	repoRoot, err := gitdeps.FindRepoRoot()
	if err != nil {
		return nil, statusOutput{}, errors.New("not inside a git repo: start the agent from your project directory")
	}

	projectID, err := gitdeps.ReadProjectID(repoRoot)
	if err != nil {
		return nil, statusOutput{}, err
	}
	if projectID == "" {
		return nil, statusOutput{}, errors.New("this repo has no stile project yet: run `stile open`")
	}

	info, err := daemon.Find()
	if errors.Is(err, daemon.ErrNotRunning) {
		return nil, statusOutput{}, errors.New("the stile daemon is not running: run `stile open`")
	}
	if err != nil {
		return nil, statusOutput{}, err
	}

	project, err := info.Project(projectID)
	if errors.Is(err, daemon.ErrProjectNotFound) {
		return nil, statusOutput{}, errors.New("this project is not registered with the stile daemon: run `stile open`")
	}
	if err != nil {
		return nil, statusOutput{}, err
	}
	return nil, statusOutput{Project: project.Name}, nil
}
