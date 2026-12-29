package daemon

import (
	"maps"
	"slices"
	"strings"

	"stile/internal/gitdeps"
	"stile/internal/ledger"
)

func sameCommit(one, other gitdeps.SourceCommit) bool {
	return one.AuthorDate == other.AuthorDate && one.AuthorName == other.AuthorName && one.AuthorEmail == other.AuthorEmail && one.Subject == other.Subject
}

func changeIDs(derived ledger.Result) []string {
	ids := []string{}
	for _, hunk := range derived.Hunks {
		ids = append(ids, hunk.ID)
	}
	for _, change := range derived.FileChanges {
		ids = append(ids, change.ID)
	}
	return ids
}

func alike(derived ledger.Result) map[string]int {
	counts := map[string]int{}
	for _, hunk := range derived.Hunks {
		fingerprint, _, _ := strings.Cut(hunk.ID, "-")
		counts[fingerprint]++
	}
	return counts
}

func untouched(before, after ledger.Result) map[string]bool {
	same := map[string]bool{}
	texts := map[string][]ledger.Line{}
	for _, hunk := range before.Hunks {
		texts[hunk.ID] = hunk.Lines
	}
	countBefore, countAfter := alike(before), alike(after)
	for _, hunk := range after.Hunks {
		fingerprint, _, _ := strings.Cut(hunk.ID, "-")
		lines, found := texts[hunk.ID]
		same[hunk.ID] = found && countBefore[fingerprint] == countAfter[fingerprint] &&
			slices.EqualFunc(lines, hunk.Lines, func(one, other ledger.Line) bool { return one.Kind == other.Kind && one.Text == other.Text })
	}
	for _, change := range after.FileChanges {
		same[change.ID] = slices.ContainsFunc(before.FileChanges, func(old ledger.FileChange) bool { return old.ID == change.ID })
	}
	return same
}

func carriedMarks(before, after ledger.Result, accepted, marked map[string]bool) (carried, changed []string) {
	same := untouched(before, after)
	old := idSet(changeIDs(before))
	lost := slices.ContainsFunc(changeIDs(before), func(id string) bool { return (accepted[id] || marked[id]) && !same[id] })
	for _, id := range changeIDs(after) {
		switch {
		case same[id] && accepted[id]:
			carried = append(carried, id)
		case same[id] && marked[id]:
			changed = append(changed, id)
		case !same[id] && lost && (accepted[id] || marked[id] || !old[id]):
			changed = append(changed, id)
		}
	}
	return carried, changed
}

type history struct {
	commits   map[string]gitdeps.BranchCommit
	sources   []gitdeps.SourceCommit
	generated map[string]bool
}

func readHistory(project Project, base, tip string) (history, error) {
	commits, err := gitdeps.BranchCommits(project.Path, base, tip)
	if err != nil {
		return history{}, err
	}
	read := history{commits: map[string]gitdeps.BranchCommit{}}
	for _, commit := range commits {
		read.commits[commit.ID] = commit
	}
	if read.sources, err = gitdeps.SourceCommits(project.Path, base, tip); err != nil {
		return history{}, err
	}
	read.generated, err = findGenerated(project, Session{BaseCommit: base}, filesOf(commits))
	return read, err
}

func (r syncRun) stoppedAmong(replayed []gitdeps.SourceCommit) []gitdeps.SourceCommit {
	if !r.Expected {
		return nil
	}
	first := slices.IndexFunc(replayed, func(source gitdeps.SourceCommit) bool {
		return len(r.Conflicted) > 0 && source.ID == r.Conflicted[0]
	})
	switch {
	case first < 0:
		return replayed
	case r.Blind:
		return replayed[first:]
	}
	return slices.DeleteFunc(slices.Clone(replayed), func(source gitdeps.SourceCommit) bool { return !slices.Contains(r.Conflicted, source.ID) })
}

func (s *projectStore) carryOver(project Project, session Session, record syncRecord, tip string) error {
	run := *record.Current
	before, err := readHistory(project, run.Base, run.Tip)
	if err != nil {
		return err
	}
	after, err := readHistory(project, run.Onto, tip)
	if err != nil {
		return err
	}
	accepted, damaged, err := s.readAccepted(project.ID, session.ID)
	if err != nil {
		return err
	}
	var marked map[string][]string
	if len(record.Done) > 0 {
		marked = record.Done[len(record.Done)-1].Changed
	}

	replayed := before.sources[slices.IndexFunc(before.sources, func(source gitdeps.SourceCommit) bool { return source.ID == run.Upstream })+1:]
	nowAt := map[string]string{}
	run.Changed = map[string][]string{}
	stopped := run.stoppedAmong(replayed)
	added := map[string]bool{}
	for _, source := range after.sources {
		derived, err := s.hunks.derive(project.Path, after.commits[source.ID], after.generated)
		if err != nil {
			return err
		}
		var old gitdeps.SourceCommit
		var oldDerived ledger.Result
		best := -1
		for _, candidate := range replayed {
			if nowAt[candidate.ID] != "" || !sameCommit(candidate, source) {
				continue
			}
			found, err := s.hunks.derive(project.Path, before.commits[candidate.ID], before.generated)
			if err != nil {
				return err
			}
			score := 0
			ids := idSet(changeIDs(found))
			for _, id := range changeIDs(derived) {
				if ids[id] {
					score += 2
				}
			}
			if candidate.Message == source.Message {
				score++
			}
			if score > best {
				old, oldDerived, best = candidate, found, score
			}
		}
		if best < 0 {
			added[source.Subject] = true
			if run.Expected {
				run.Changed[source.ID] = changeIDs(derived)
			}
			continue
		}
		nowAt[old.ID] = source.ID

		notes, err := s.readAnnotations(project.ID, session.ID, old.ID)
		if err != nil {
			return err
		}
		ids := idSet(changeIDs(derived))
		maps.DeleteFunc(notes, func(id string, _ Annotation) bool { return !ids[id] })
		already, err := s.readAnnotations(project.ID, session.ID, source.ID)
		if err != nil {
			return err
		}
		maps.Copy(notes, already)
		if len(notes) > 0 {
			if err := s.writeAnnotations(project.ID, session.ID, source.ID, notes); err != nil {
				return err
			}
		}

		carried, changed := carriedMarks(oldDerived, derived, idSet(accepted[old.ID]), idSet(marked[old.ID]))
		if slices.ContainsFunc(stopped, func(commit gitdeps.SourceCommit) bool { return sameCommit(commit, source) }) {
			carried, changed = nil, changeIDs(derived)
			delete(accepted, source.ID)
		}
		if len(carried) > 0 {
			accepted[source.ID] = carried
		}
		if len(changed) > 0 {
			run.Changed[source.ID] = changed
		}
	}
	for _, source := range before.sources {
		run.Commits = append(run.Commits, commitPair{Old: source.ID, New: nowAt[source.ID]})
	}
	gone := slices.DeleteFunc(slices.Clone(replayed), func(source gitdeps.SourceCommit) bool { return nowAt[source.ID] != "" || added[source.Subject] })
	if run.Dropped, err = droppedOnto(project.Path, run.Onto, gone); err != nil {
		return err
	}

	if damaged == "" && len(accepted) > 0 {
		path, err := s.syncPath(project.ID, session.ID, acceptedFileName)
		if err != nil {
			return err
		}
		if err := writeJSONFile(path, accepted); err != nil {
			return err
		}
	}
	if run.Upstream != run.Base {
		applied, err := s.readApplied(project.ID, session.ID)
		if err != nil {
			return err
		}
		if len(applied) > 0 {
			applied[len(applied)-1].Tip = run.Onto
			if err := s.writeApplied(project.ID, session.ID, applied); err != nil {
				return err
			}
		}
	}
	session.BaseCommit = run.Onto
	if err := s.saveSession(project.ID, session); err != nil {
		return err
	}

	files, err := gitdeps.ChangedFiles(project.Path, run.Tip, tip)
	if err != nil {
		return err
	}
	started := len(before.sources) > 0 || !s.readActivity(project.ID, session.ID).Since.IsZero()
	if len(files) > 0 && started {
		if record.Untested != nil {
			files = append(files, record.Untested.Files...)
			slices.Sort(files)
			files = slices.Compact(files)
		}
		record.Untested = &Sync{State: syncUntested, Branch: run.Branch, Files: files}
	}
	record.Report, record.Kept = nil, nil
	record.Done = append(record.Done, run)
	record.Current = nil
	if err := s.writeSync(project.ID, session.ID, record); err != nil {
		return err
	}
	s.announceStanding(project.ID)
	return nil
}

func droppedOnto(repo, onto string, gone []gitdeps.SourceCommit) ([]droppedCommit, error) {
	if len(gone) == 0 {
		return nil, nil
	}
	merger, err := gitdeps.NewScratchMerger(repo)
	if err != nil {
		return nil, err
	}
	defer merger.Close()
	tree, err := gitdeps.TreeID(repo, onto)
	if err != nil {
		return nil, err
	}
	var dropped []droppedCommit
	for _, source := range gone {
		merged, err := merger.Merge(source.ID+"^", onto, source.ID)
		if err != nil {
			return nil, err
		}
		dropped = append(dropped, droppedCommit{Subject: source.Subject, Had: !merged.Conflicted && merged.Tree == tree})
	}
	return dropped, nil
}
