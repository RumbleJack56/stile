package gitdeps

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type CommitChanges struct {
	Commit
	paths [][]string
}

func (c CommitChanges) Touches(names []string) bool {
	return slices.ContainsFunc(slices.Concat(c.paths...), func(path string) bool {
		return slices.ContainsFunc(names, func(name string) bool { return path == name || strings.HasPrefix(path, name+"/") })
	})
}

func NamesOf(file string, newestFirst []CommitChanges) []string {
	names := []string{file}
	for _, commit := range newestFirst {
		for _, change := range commit.paths {
			if len(change) == 2 && (slices.Contains(names, change[0]) || slices.Contains(names, change[1])) {
				names = append(names, change...)
			}
		}
	}
	return names
}

func MaybePresent(repoRoot, onto, base, tip string) ([]string, error) {
	output, err := quick.run(repoRoot, "cherry", onto, tip, base)
	if err != nil {
		return nil, fmt.Errorf("comparing the commits of %s with %s: %w", tip, onto, err)
	}
	commits, err := RevList(repoRoot, base, tip)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(commits, func(commit string) bool { return strings.Contains(output, "+ "+commit) }), nil
}

type TrialMerge struct {
	Tree       string
	Files      []string
	Conflicted bool
}

func TryMerge(repoRoot, base, onto, tip string) (TrialMerge, error) {
	gitDir, err := CommonDir(repoRoot)
	if err != nil {
		return TrialMerge{}, err
	}
	scratchObjects, err := os.MkdirTemp("", "stile-merge-*")
	if err != nil {
		return TrialMerge{}, err
	}
	defer os.RemoveAll(scratchObjects)

	quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(filepath.Join(gitDir, "objects"))
	leavingNoObjects := gitCommand{limit: quickLimit, env: []string{
		"GIT_OBJECT_DIRECTORY=" + scratchObjects,
		`GIT_ALTERNATE_OBJECT_DIRECTORIES="` + quoted + `"`,
	}}
	output, err := leavingNoObjects.run(repoRoot, "merge-tree", "--write-tree", "-z", "--name-only", "--no-messages", "--merge-base="+base, onto, tip)
	if output == "" || err != nil && !foundNothing(err) {
		return TrialMerge{}, fmt.Errorf("trying to merge %s into %s: %w", tip, onto, err)
	}
	fields := splitNUL(output)
	merged := TrialMerge{Tree: fields[0], Conflicted: err != nil}
	for _, file := range fields[1:] {
		merged.Files = append(merged.Files, strings.TrimSuffix(strings.TrimSuffix(file, "~"+onto), "~"+tip))
	}
	slices.Sort(merged.Files)
	merged.Files = slices.Compact(merged.Files)
	return merged, nil
}

func ListChanges(repoRoot, base, tip string) ([]CommitChanges, error) {
	output, err := quick.run(repoRoot, "log", "--no-show-signature", "-z", "-M", "--name-status", "--ignore-submodules=none", "--format=%x01%H%x00%s", base+".."+tip, "--")
	if err != nil {
		return nil, fmt.Errorf("listing the files changed since %s: %w", base, err)
	}
	commits := []CommitChanges{}
	for _, record := range strings.Split(output, "\x01")[1:] {
		fields := splitNUL(record)
		commit := CommitChanges{Commit: Commit{ID: fields[0], Subject: fields[1]}}
		for rest := fields[2:]; len(rest) > 1; {
			paths := 1
			if strings.HasPrefix(strings.TrimSpace(rest[0]), "R") {
				paths = 2
			}
			commit.paths = append(commit.paths, rest[1:1+paths])
			rest = rest[1+paths:]
		}
		commits = append(commits, commit)
	}
	return commits, nil
}
