package gitdeps

import (
	"errors"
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

func Renames(repoRoot, from, to string) (CommitChanges, error) {
	output, err := quick.run(repoRoot, "diff", "-z", "-M", "--diff-filter=R", "--name-status", from, to, "--")
	if err != nil {
		return CommitChanges{}, fmt.Errorf("listing the files renamed between %s and %s: %w", from, to, err)
	}
	var renames CommitChanges
	for fields := splitNUL(output); len(fields) >= 3; fields = fields[3:] {
		renames.paths = append(renames.paths, fields[1:3])
	}
	return renames, nil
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

var ErrSigning = errors.New("git could not sign a commit")

type TrialMerge struct {
	Tree       string
	Files      []string
	Conflicted bool
}

type Merger struct {
	repoRoot string
	git      gitCommand
	sign     []string
	scratch  string
}

func NewMerger(repoRoot string) (Merger, error) {
	output, err := quick.run(repoRoot, "config", "--type=bool", "--default=false", "--get", "commit.gpgsign")
	if err != nil {
		return Merger{}, fmt.Errorf("reading commit.gpgsign: %w", err)
	}
	merger := Merger{repoRoot: repoRoot, git: slow}
	if strings.TrimSpace(output) == "true" {
		merger.sign = []string{"-S"}
	}
	return merger, nil
}

func NewScratchMerger(repoRoot string) (Merger, error) {
	gitDir, err := CommonDir(repoRoot)
	if err != nil {
		return Merger{}, err
	}
	scratch, err := os.MkdirTemp("", "stile-merge-*")
	if err != nil {
		return Merger{}, err
	}
	env := append(borrowingObjects(filepath.Join(gitDir, "objects"), scratch), "GIT_COMMITTER_NAME=Stile", "GIT_COMMITTER_EMAIL=stile@localhost")
	return Merger{repoRoot: repoRoot, scratch: scratch, git: gitCommand{limit: quickLimit, env: env}}, nil
}

func borrowingObjects(objects, scratch string) []string {
	quoted := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(objects)
	return []string{"GIT_OBJECT_DIRECTORY=" + scratch, `GIT_ALTERNATE_OBJECT_DIRECTORIES="` + quoted + `"`}
}

func (m Merger) Close() {
	os.RemoveAll(m.scratch)
}

func (m Merger) Merge(base, onto, tip string) (TrialMerge, error) {
	output, err := m.git.run(m.repoRoot, "merge-tree", "--write-tree", "-z", "--name-only", "--no-messages", "--merge-base="+base, onto, tip)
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

func (m Merger) Commit(tree, parent string, author SourceCommit, message string) (string, error) {
	writing := m.git
	writing.input = message
	writing.env = slices.Concat(m.git.env, []string{"GIT_AUTHOR_NAME=" + author.AuthorName, "GIT_AUTHOR_EMAIL=" + author.AuthorEmail, "GIT_AUTHOR_DATE=" + author.AuthorDate})
	output, err := writing.run(m.repoRoot, "commit-tree", slices.Concat(m.sign, []string{tree, "-p", parent, "-F", "-"})...)
	if err != nil && m.sign != nil && !errors.Is(err, ErrTooSlow) {
		return "", fmt.Errorf("%w: %w", ErrSigning, err)
	}
	return strings.TrimSpace(output), err
}

func ListChanges(repoRoot, base, tip string) ([]CommitChanges, error) {
	output, err := quick.run(repoRoot, "log", "--no-show-signature", "-z", "-M", "--name-status", "--ignore-submodules=none", "--format=%x00%x01%H%x00%s", base+".."+tip, "--")
	if err != nil {
		return nil, fmt.Errorf("listing the files changed since %s: %w", base, err)
	}
	commits := []CommitChanges{}
	for _, record := range logRecords(output) {
		fields := strings.Split(record, "\x00")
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
