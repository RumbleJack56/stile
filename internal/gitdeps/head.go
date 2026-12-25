package gitdeps

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func HeadFingerprint(repoRoot string) string {
	dotGit := filepath.Join(repoRoot, ".git")
	gitDir := pointedAt(dotGit, "gitdir: ", repoRoot, dotGit)
	common := pointedAt(filepath.Join(gitDir, "commondir"), "", gitDir, gitDir)

	head, _ := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	ref := strings.TrimPrefix(strings.TrimSpace(string(head)), "ref: ")
	tip, _ := os.ReadFile(filepath.Join(common, ref))
	packed := ""
	if info, err := os.Stat(filepath.Join(common, "packed-refs")); err == nil {
		packed = fmt.Sprintf("%d %d", info.ModTime().UnixNano(), info.Size())
	}
	own, _ := os.ReadFile(filepath.Join(gitDir, "reftable", "tables.list"))
	shared, _ := os.ReadFile(filepath.Join(common, "reftable", "tables.list"))
	return strings.Join([]string{string(head), string(tip), packed, string(own), string(shared)}, "\x00")
}

func pointedAt(file, prefix, from, otherwise string) string {
	content, err := os.ReadFile(file)
	if err != nil {
		return otherwise
	}
	path := strings.TrimPrefix(strings.TrimSpace(string(content)), prefix)
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(from, path)
}

func HasMerges(repoRoot, base, tip string) (bool, error) {
	output, err := quick.run(repoRoot, "rev-list", "--merges", "--max-count=1", base+".."+tip, "--")
	if err != nil {
		return false, fmt.Errorf("looking for merges since %s: %w", base, err)
	}
	return output != "", nil
}
