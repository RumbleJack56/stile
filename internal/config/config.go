package config

import (
	"fmt"
	"os"
	"path/filepath"

	"stile/internal/gitdeps"
)

const (
	FileName          = "stile.toml"
	defaultBaseBranch = "main"
)

func WriteDefault(repoRoot string) (written bool, err error) {
	path := filepath.Join(repoRoot, FileName)
	if _, err := os.Stat(path); err == nil {
		return false, nil
	}

	baseBranch := defaultBaseBranch
	if currentBranch, err := gitdeps.CurrentBranch(repoRoot); err == nil {
		baseBranch = currentBranch
	}

	content := fmt.Sprintf("[project]\nname = %q\nbase_branch = %q\n", filepath.Base(repoRoot), baseBranch)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return false, err
	}
	return true, nil
}
