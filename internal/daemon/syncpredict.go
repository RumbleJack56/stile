package daemon

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"stile/internal/gitdeps"
)

type rebasePrediction struct {
	conflicts []string
	written   []string
}

func (m mergeInput) predictRebase() (rebasePrediction, error) {
	merger, err := gitdeps.NewScratchMerger(m.repo)
	if err != nil {
		return rebasePrediction{}, err
	}
	defer merger.Close()

	result, err := m.build(merger, replayStrategy, Session{})
	if err != nil {
		return rebasePrediction{}, err
	}
	spans := [][2]string{{m.tip, m.onto}}
	var predicted rebasePrediction
	if result.conflicted {
		predicted.conflicts = result.files
	} else {
		final := m.onto
		if len(result.commits) > 0 {
			final = result.commits[len(result.commits)-1]
		}
		spans = append(spans, [2]string{m.tip, final})
	}
	sources, err := gitdeps.SourceCommits(m.repo, m.base, m.tip)
	if err != nil {
		return rebasePrediction{}, err
	}
	for _, source := range sources {
		spans = append(spans, [2]string{source.ID + "^", source.ID})
	}
	for _, span := range spans {
		files, err := merger.ChangedFiles(span[0], span[1])
		if err != nil {
			return rebasePrediction{}, err
		}
		predicted.written = append(predicted.written, files...)
	}
	slices.Sort(predicted.written)
	predicted.written = slices.Compact(predicted.written)
	return predicted, nil
}

func (s *projectStore) predictSync(input mergeInput) (rebasePrediction, error) {
	once, _ := s.rebasePredictions.LoadOrStore(input, sync.OnceValues(input.predictRebase))
	predicted, err := once.(func() (rebasePrediction, error))()
	if err != nil {
		s.rebasePredictions.Delete(input)
	}
	return predicted, err
}

func hiddenByGit(worktree string, written []string) (string, error) {
	listed, err := gitdeps.TrackedFiles(worktree)
	if err != nil {
		return "", err
	}
	tracked := idSet(listed)
	for _, path := range written {
		parts := strings.Split(path, "/")
		for depth := range parts {
			prefix := strings.Join(parts[:depth+1], "/")
			info, err := os.Lstat(filepath.Join(worktree, prefix))
			if err != nil {
				break
			}
			if !info.IsDir() {
				if !tracked[prefix] {
					return prefix, nil
				}
				break
			}
			if depth < len(parts)-1 || tracked[prefix] {
				continue
			}
			found := ""
			filepath.WalkDir(filepath.Join(worktree, prefix), func(inside string, entry fs.DirEntry, err error) error {
				relative, _ := filepath.Rel(worktree, inside)
				if err != nil || !entry.IsDir() && !tracked[filepath.ToSlash(relative)] {
					found = filepath.ToSlash(relative)
					return fs.SkipAll
				}
				return nil
			})
			if found != "" {
				return found, nil
			}
		}
	}
	return "", nil
}
