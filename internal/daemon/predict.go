package daemon

import (
	"log"
	"regexp"
	"slices"
	"strings"
	"sync"

	"stile/internal/gitdeps"
)

const (
	squashStrategy = "squash"
	replayStrategy = "replay"
)

var endsInTrailers = regexp.MustCompile(`\n\n(([A-Za-z0-9-]+: |\(cherry picked from commit ).*(\n|$))+$`)

type mergeInput struct {
	repo string
	base string
	onto string
	tip  string
}

type mergeResult struct {
	commits    []string
	skipped    int
	conflicted bool
	files      []string
	stoppedAt  *gitdeps.Commit
}

type mergeConflict struct {
	File    string           `json:"file"`
	Session []gitdeps.Commit `json:"session"`
	Branch  []gitdeps.Commit `json:"branch"`
}

type mergePrediction struct {
	Commits    int             `json:"commits"`
	Skipped    int             `json:"skipped"`
	Conflicted bool            `json:"conflicted"`
	StoppedAt  *gitdeps.Commit `json:"stopped_at,omitempty"`
	Conflicts  []mergeConflict `json:"conflicts"`
}

func replayMessage(source gitdeps.SourceCommit) string {
	message := strings.TrimRight(source.Message, "\n")
	separator := "\n\n"
	if endsInTrailers.MatchString(message) {
		separator = "\n"
	}
	return message + separator + "(cherry picked from commit " + source.ID + ")\n"
}

func squashMessage(session Session, sources []gitdeps.SourceCommit) string {
	message := session.Title + "\n\n"
	if session.Brief != "" {
		message += session.Brief + "\n\n"
	}
	for _, source := range sources {
		message += "- " + source.Subject + "\n"
	}
	return message
}

func (m mergeInput) build(merger gitdeps.Merger, strategy string, session Session) (mergeResult, error) {
	var result mergeResult
	sources, err := gitdeps.SourceCommits(m.repo, m.base, m.tip)
	if err != nil || len(sources) == 0 {
		return result, err
	}
	tree, err := gitdeps.TreeID(m.repo, m.onto)
	if err != nil {
		return result, err
	}
	onto := m.onto
	add := func(base, tip string, author gitdeps.SourceCommit, message string) error {
		merged, err := merger.Merge(base, onto, tip)
		switch {
		case err != nil:
			return err
		case merged.Conflicted:
			result.conflicted, result.files = true, merged.Files
		case merged.Tree == tree:
			result.skipped++
		default:
			if onto, err = merger.Commit(merged.Tree, onto, author, message); err != nil {
				return err
			}
			tree = merged.Tree
			result.commits = append(result.commits, onto)
		}
		return nil
	}

	if strategy == squashStrategy {
		mergeBase, err := gitdeps.MergeBase(m.repo, m.base, m.tip)
		if err != nil {
			return result, err
		}
		return result, add(mergeBase, m.tip, sources[len(sources)-1], squashMessage(session, sources))
	}
	for _, source := range sources {
		if err := add(source.ID+"^", source.ID, source, replayMessage(source)); err != nil {
			return result, err
		}
		if result.conflicted {
			result.stoppedAt = &source.Commit
			break
		}
	}
	return result, nil
}

func (m mergeInput) predict() (map[string]mergePrediction, error) {
	merger, err := gitdeps.NewScratchMerger(m.repo)
	if err != nil {
		return nil, err
	}
	defer merger.Close()

	predictions := map[string]mergePrediction{}
	for _, strategy := range []string{squashStrategy, replayStrategy} {
		result, err := m.build(merger, strategy, Session{})
		if err != nil {
			return nil, err
		}
		conflicts, err := m.conflictsIn(result.files)
		if err != nil {
			return nil, err
		}
		predictions[strategy] = mergePrediction{Commits: len(result.commits), Skipped: result.skipped, Conflicted: result.conflicted, StoppedAt: result.stoppedAt, Conflicts: conflicts}
	}
	return predictions, nil
}

func (m mergeInput) conflictsIn(files []string) ([]mergeConflict, error) {
	conflicts := []mergeConflict{}
	if len(files) == 0 {
		return conflicts, nil
	}
	mergeBase, err := gitdeps.MergeBase(m.repo, m.base, m.tip)
	if err != nil {
		return nil, err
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
	for _, file := range files {
		names := gitdeps.NamesOf(file, both)
		conflicts = append(conflicts, mergeConflict{File: file, Session: touching(names, sessionCommits), Branch: touching(names, branchCommits)})
	}
	return conflicts, nil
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

func (s *projectStore) predictApply(project Project, session Session, status applyStatus) map[string]mergePrediction {
	if !status.Ready {
		return nil
	}
	predictions, err := s.predict(mergeInput{repo: project.Path, base: session.BaseCommit, onto: status.Head, tip: status.Tip})
	if err != nil {
		log.Printf("predict a merge in %s: %v", project.Path, err)
	}
	return predictions
}

func (s *projectStore) predict(input mergeInput) (map[string]mergePrediction, error) {
	once, _ := s.predictions.LoadOrStore(input, sync.OnceValues(input.predict))
	predictions, err := once.(func() (map[string]mergePrediction, error))()
	if err != nil {
		s.predictions.Delete(input)
	}
	return predictions, err
}
