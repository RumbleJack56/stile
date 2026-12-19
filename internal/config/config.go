package config

import (
	"fmt"
	"os"
	"path/filepath"
)

const FileName = "stile.toml"

func WriteDefault(repoRoot string) (written bool, err error) {
	path := filepath.Join(repoRoot, FileName)
	if _, err := os.Stat(path); err == nil {
		return false, nil
	}

	content := fmt.Sprintf("[project]\nname = %q\n", filepath.Base(repoRoot))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return false, err
	}
	return true, nil
}
