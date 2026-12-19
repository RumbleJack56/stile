package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	ConfigFileName = ".mcp.json"
	serverName     = "stile"
)

type Change string

const (
	Created   Change = "created"
	Added     Change = "added"
	Unchanged Change = "unchanged"
)

func InstallConfig(repoRoot string) (Change, error) {
	path := filepath.Join(repoRoot, ConfigFileName)
	change := Created
	file := map[string]json.RawMessage{}
	servers := map[string]json.RawMessage{}

	content, err := os.ReadFile(path)
	switch {
	case err == nil:
		change = Added
		if err := json.Unmarshal(content, &file); err != nil {
			return "", fmt.Errorf("%s is not valid JSON (%v), add the %s server to it yourself", ConfigFileName, err, serverName)
		}
		if rawServers, ok := file["mcpServers"]; ok {
			if err := json.Unmarshal(rawServers, &servers); err != nil {
				return "", fmt.Errorf("mcpServers in %s is not an object, add the %s server to it yourself", ConfigFileName, serverName)
			}
		}
	case !errors.Is(err, fs.ErrNotExist):
		return "", err
	}

	if _, ok := servers[serverName]; ok {
		return Unchanged, nil
	}

	servers[serverName] = json.RawMessage(`{"command":"stile","args":["mcp"]}`)
	file["mcpServers"], err = json.Marshal(servers)
	if err != nil {
		return "", err
	}
	output, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, append(output, '\n'), 0o644); err != nil {
		return "", err
	}
	return change, nil
}
