package daemon

import (
	"log"
	"slices"
	"sync"

	"stile/internal/gitdeps"
)

type mergeInput struct {
	repo string
	base string
	onto string
	tip  string
}

type mergeConflict struct {
	File    string           `json:"file"`
	Session []gitdeps.Commit `json:"session"`
	Branch  []gitdeps.Commit `json:"branch"`
}

type mergePrediction struct {
	AlreadyOnBranch int             `json:"already_on_branch"`
	Conflicted      bool            `json:"conflicted"`
	Conflicts       []mergeConflict `json:"conflicts"`
}

func (m mergeInput) predict() (*mergePrediction, error) {
	version, err := gitdeps.DetectVersion()
	if err != nil || !version.AtLeast(2, 40) {
		return nil, err
	}
	there, err := m.alreadyThere()
	if err != nil {
		return nil, err
	}
	mergeBase, err := gitdeps.MergeBase(m.repo, m.base, m.tip)
	if err != nil {
		return nil, err
	}
	merged, err := gitdeps.TryMerge(m.repo, mergeBase, m.onto, m.tip)
	if err != nil {
		return nil, err
	}
	prediction := &mergePrediction{AlreadyOnBranch: there, Conflicted: merged.Conflicted, Conflicts: []mergeConflict{}}
	if len(merged.Files) == 0 {
		return prediction, nil
	}
	sessionCommits, err := gitdeps.ListChanges(m.repo, mergeBase, m.tip)
	if err != nil {
		return nil, err
	}
	branchCommits, err := gitdeps.ListChanges(m.repo, mergeBase, m.onto)
	if err != nil {
		return nil, err
	}
	both := slices.Concat(sessionCommits, branchCommits)
	for _, file := range merged.Files {
		names := gitdeps.NamesOf(file, both)
		prediction.Conflicts = append(prediction.Conflicts, mergeConflict{File: file, Session: touching(names, sessionCommits), Branch: touching(names, branchCommits)})
	}
	return prediction, nil
}

func (m mergeInput) alreadyThere() (int, error) {
	candidates, err := gitdeps.MaybePresent(m.repo, m.onto, m.base, m.tip)
	if err != nil || len(candidates) == 0 {
		return 0, err
	}
	unchanged, err := gitdeps.TreeID(m.repo, m.onto)
	if err != nil {
		return 0, err
	}
	there := 0
	for _, commit := range candidates {
		merged, err := gitdeps.TryMerge(m.repo, commit+"^", m.onto, commit)
		if err != nil {
			return 0, err
		}
		if !merged.Conflicted && merged.Tree == unchanged {
			there++
		}
	}
	return there, nil
}

func touching(names []string, commits []gitdeps.CommitChanges) []gitdeps.Commit {
	found := []gitdeps.Commit{}
	for _, commit := range commits {
		if commit.Touches(names) {
			found = append(found, commit.Commit)
		}
	}
	slices.Reverse(found)
	return found
}

func (s *projectStore) predictApply(project Project, session Session, commits []gitdeps.BranchCommit, status applyStatus) *mergePrediction {
	if !status.Ready {
		return nil
	}
	head, err := gitdeps.HeadCommit(project.Path)
	if err != nil {
		return nil
	}
	input := mergeInput{repo: project.Path, base: session.BaseCommit, onto: head, tip: commits[0].ID}
	once, _ := s.predictions.LoadOrStore(input, sync.OnceValues(input.predict))
	prediction, err := once.(func() (*mergePrediction, error))()
	if err != nil {
		s.predictions.Delete(input)
		log.Printf("predict a merge in %s: %v", input.repo, err)
	}
	return prediction
}
