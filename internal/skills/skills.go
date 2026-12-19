package skills

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

const installDir = ".claude/skills"

//go:embed stile-protocol
var bundled embed.FS

type Result struct {
	Path    string
	Written bool
}

func Install(repoRoot string) ([]Result, error) {
	entries, err := fs.ReadDir(bundled, ".")
	if err != nil {
		return nil, err
	}

	var results []Result
	for _, entry := range entries {
		relativePath := filepath.Join(installDir, entry.Name())
		if _, err := os.Stat(filepath.Join(repoRoot, relativePath)); err == nil {
			results = append(results, Result{Path: relativePath})
			continue
		}
		if err := copyBundled(entry.Name(), filepath.Join(repoRoot, installDir)); err != nil {
			return results, err
		}
		results = append(results, Result{Path: relativePath, Written: true})
	}
	return results, nil
}

func copyBundled(name, destinationRoot string) error {
	return fs.WalkDir(bundled, name, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		destination := filepath.Join(destinationRoot, filepath.FromSlash(path))
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		content, err := bundled.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, content, 0o644)
	})
}
