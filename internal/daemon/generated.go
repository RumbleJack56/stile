package daemon

import (
	"stile/internal/gitdeps"
	"stile/internal/ledger"
)

func filesOf(commits []gitdeps.BranchCommit) []gitdeps.FileLines {
	var files []gitdeps.FileLines
	for _, commit := range commits {
		files = append(files, commit.Files...)
	}
	return files
}

func findGenerated(project Project, session Session, files []gitdeps.FileLines) (map[string]bool, error) {
	paths := make([]string, len(files))
	for index, file := range files {
		paths[index] = file.Path
	}
	trusted, err := gitdeps.MergeBase(project.Path, session.BaseCommit, "HEAD")
	if err != nil {
		return nil, err
	}
	attributes, err := gitdeps.LinguistGenerated(project.Path, trusted, paths)
	if err != nil {
		return nil, err
	}
	generated := map[string]bool{}
	for _, path := range paths {
		generated[path] = ledger.IsGenerated(path, attributes[path])
	}
	return generated, nil
}

func countedLines(files []gitdeps.FileLines, generated map[string]bool) (added, removed int) {
	for _, file := range files {
		if !generated[file.Path] {
			added += file.Added
			removed += file.Removed
		}
	}
	return added, removed
}

func summarizeCommit(commit gitdeps.BranchCommit, generated map[string]bool) commitSummary {
	added, removed := countedLines(commit.Files, generated)
	return commitSummary{BranchCommit: commit, Added: added, Removed: removed, Large: ledger.IsLargeCommit(added, removed)}
}

func sessionCommits(project Project, session Session) ([]gitdeps.BranchCommit, map[string]bool, error) {
	commits, err := gitdeps.BranchCommits(project.Path, session.BaseCommit, "refs/heads/"+session.Branch)
	if err != nil {
		return nil, nil, err
	}
	generated, err := findGenerated(project, session, filesOf(commits))
	return commits, generated, err
}
