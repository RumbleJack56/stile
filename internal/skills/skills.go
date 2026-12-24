package skills

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"stile/internal/gitdeps"
)

const (
	CopyPath = ".agents/skills/stile-protocol"
	LinkPath = ".claude/skills/stile-protocol"
)

//go:embed stile-protocol/SKILL.md
var skill []byte

func Install(repoRoot string, update bool) (lines []string, outdated bool, err error) {
	for _, path := range []string{CopyPath, LinkPath} {
		full := filepath.Join(repoRoot, path)
		content, readErr := os.ReadFile(filepath.Join(full, "SKILL.md"))
		installed := readErr == nil && bytes.Equal(bytes.ReplaceAll(content, []byte("\r\n"), []byte("\n")), skill)
		if path == LinkPath {
			installed = isLinked(repoRoot) || installed && !update
		}
		if installed {
			continue
		}
		if !filepath.IsLocal(Location(repoRoot, path)) {
			return append(lines, path+" leads outside this repo, so Stile leaves it alone: put the skill there yourself"), outdated, nil
		}

		done, oldCopy := "installed", ""
		if _, err := os.Lstat(full); err == nil {
			if !update {
				outdated = true
				problem := "is older than this build, or edited"
				if readErr != nil {
					problem = "is incomplete"
				}
				lines = append(lines, path+" "+problem)
				continue
			}
			aside, err := moveAside(repoRoot, path)
			if err != nil {
				return lines, outdated, err
			}
			done, oldCopy = "updated", ", the old copy is in "+aside
		}
		if err := create(repoRoot, path); err != nil {
			return lines, outdated, fmt.Errorf("cannot create %s (%w)%s. Remove what is in the way or allow links here, then run `stile init` again", path, err, oldCopy)
		}
		lines = append(lines, done+" "+path+oldCopy)
	}
	if outdated {
		lines = append(lines, "to replace it, run: stile init --update-skill")
	}
	if len(lines) == 0 {
		lines = append(lines, CopyPath+" matches this build")
	}
	return lines, outdated, nil
}

func Location(repoRoot, path string) string {
	parent, name := filepath.Split(path)
	folder, err := filepath.EvalSymlinks(filepath.Join(repoRoot, parent))
	if err != nil {
		return filepath.Join(Location(repoRoot, filepath.Clean(parent)), name)
	}
	relative, err := filepath.Rel(repoRoot, folder)
	if err != nil {
		return path
	}
	return filepath.Join(relative, name)
}

func isLinked(repoRoot string) bool {
	source, sourceErr := os.Stat(filepath.Join(repoRoot, CopyPath))
	link, linkErr := os.Stat(filepath.Join(repoRoot, LinkPath))
	return sourceErr == nil && linkErr == nil && os.SameFile(source, link)
}

func moveAside(repoRoot, path string) (string, error) {
	gitDir, err := gitdeps.CommonDir(repoRoot)
	if err != nil {
		return "", err
	}
	aside := filepath.Join(gitDir, "stile-replaced", time.Now().Format("20060102-150405.000000000"), path)
	err = os.MkdirAll(filepath.Dir(aside), 0o755)
	if err == nil {
		err = os.Rename(filepath.Join(repoRoot, path), aside)
	}
	if err != nil {
		return "", fmt.Errorf("%s was left as it is (%w): move it away yourself, then run `stile init` again", path, err)
	}
	return aside, nil
}

func create(repoRoot, path string) error {
	full := filepath.Join(repoRoot, path)
	if path == CopyPath {
		if err := os.MkdirAll(full, 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(full, "SKILL.md"), skill, 0o644)
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	target, err := filepath.Rel(filepath.Dir(Location(repoRoot, path)), CopyPath)
	if err != nil {
		return err
	}
	return os.Symlink(target, full)
}
