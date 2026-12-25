package daemon

import (
	"cmp"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"

	"stile/internal/gitdeps"
)

const siblingsAtOnce = 4

type Sibling struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	State       string   `json:"state"`
	Files       []string `json:"files"`
	Conflicts   []string `json:"conflicts"`
	Uncommitted []string `json:"uncommitted"`
}

type sessionWork struct {
	branchPart
	files       []string
	uncommitted []string
}

type branchPart struct {
	fork string
	tip  string
}

type branchPair struct {
	repo  string
	one   branchPart
	other branchPart
}

func workOf(project Project, session Session) (sessionWork, error) {
	tip, err := gitdeps.ResolveCommit(project.Path, session.ref())
	if err != nil {
		return sessionWork{}, err
	}
	fork, err := gitdeps.MergeBase(project.Path, session.BaseCommit, tip)
	if err != nil {
		return sessionWork{}, err
	}
	committed, err := gitdeps.ChangedFiles(project.Path, fork, tip)
	if err != nil {
		return sessionWork{}, err
	}
	uncommitted, err := gitdeps.UncommittedPaths(session.Worktree)
	if err != nil {
		return sessionWork{}, err
	}
	slices.Sort(uncommitted)
	files := slices.Concat(committed, uncommitted)
	slices.Sort(files)
	return sessionWork{branchPart: branchPart{fork, tip}, files: slices.Compact(files), uncommitted: uncommitted}, nil
}

func within(files []string, sortedSets ...[]string) []string {
	kept := []string{}
	for _, file := range files {
		if slices.ContainsFunc(sortedSets, func(set []string) bool {
			_, found := slices.BinarySearch(set, file)
			return found
		}) {
			kept = append(kept, file)
		}
	}
	return kept
}

func (p branchPair) conflictingNames() ([]string, error) {
	merger, err := gitdeps.NewScratchMerger(p.repo)
	if err != nil {
		return nil, err
	}
	defer merger.Close()

	merged, err := merger.Merge(p.one.fork, p.one.tip, p.other.tip)
	if err != nil {
		return nil, err
	}
	conflicting := merged.Files
	if len(conflicting) > 0 && p.one.fork != p.other.fork {
		merged, err := merger.Merge(p.other.fork, p.one.tip, p.other.tip)
		if err != nil {
			return nil, err
		}
		conflicting = within(conflicting, merged.Files)
	}
	if len(conflicting) == 0 {
		return nil, nil
	}
	var changes []gitdeps.CommitChanges
	for _, part := range []branchPart{p.one, p.other} {
		commits, err := gitdeps.ListChanges(p.repo, part.fork, part.tip)
		if err != nil {
			return nil, err
		}
		changes = append(changes, commits...)
	}
	var names []string
	for _, file := range conflicting {
		names = append(names, gitdeps.NamesOf(file, changes)...)
	}
	slices.Sort(names)
	return names, nil
}

func (s *projectStore) sibling(project Project, own sessionWork, other Session, refs map[string]string) (*Sibling, error) {
	if err := s.inspect(project, other, refs).Refusal(); err != nil {
		return nil, err
	}
	applied, err := s.settleApplied(project, other.ID)
	if err != nil {
		return nil, err
	}
	if applied != nil {
		tip, err := gitdeps.ResolveCommit(project.Path, other.ref())
		if err != nil || applied.Tip == "" || applied.Tip == tip {
			return nil, err
		}
	}
	theirs, err := workOf(project, other)
	if err != nil {
		return nil, err
	}
	shared := within(own.files, theirs.files)
	if len(shared) == 0 {
		return nil, nil
	}

	pair := branchPair{project.Path, own.branchPart, theirs.branchPart}
	if pair.one.tip > pair.other.tip {
		pair.one, pair.other = pair.other, pair.one
	}
	once, _ := s.overlaps.LoadOrStore(pair, sync.OnceValues(pair.conflictingNames))
	conflicting, err := once.(func() ([]string, error))()
	if err != nil {
		s.overlaps.Delete(pair)
		return nil, err
	}
	return &Sibling{ID: other.ID, Title: other.Title, Files: shared, Conflicts: within(shared, conflicting), Uncommitted: within(shared, own.uncommitted, theirs.uncommitted)}, nil
}

func (s *projectStore) siblings(project Project, session Session) []Sibling {
	siblings := []Sibling{}
	if session.Archived != nil {
		return siblings
	}
	own, err := workOf(project, session)
	if err != nil {
		log.Printf("finding the siblings of session %q: %v", session.ID, err)
		return siblings
	}
	sessions, err := s.listSessions(project.ID)
	if err != nil {
		log.Printf("finding the siblings of session %q: %v", session.ID, err)
		return siblings
	}
	refs, _ := gitdeps.SessionRefs(project.Path)

	found := make([]*Sibling, len(sessions))
	slots := make(chan struct{}, siblingsAtOnce)
	var gathering sync.WaitGroup
	for index, other := range sessions {
		if other.ID == session.ID || other.Archived != nil {
			continue
		}
		slots <- struct{}{}
		gathering.Go(func() {
			defer func() { <-slots }()
			var err error
			if found[index], err = s.sibling(project, own, other, refs); err != nil {
				log.Printf("leaving session %q out of the siblings of %q: %v", other.ID, session.ID, err)
			}
		})
	}
	gathering.Wait()

	var activities []Activity
	for _, sibling := range found {
		if sibling != nil {
			siblings = append(siblings, *sibling)
			activities = append(activities, s.readActivity(project.ID, sibling.ID))
		}
	}
	activities, _ = currentActivities(activities...)
	for index, activity := range activities {
		siblings[index].State = activity.State
	}
	slices.SortFunc(siblings, func(a, b Sibling) int {
		return cmp.Or(cmp.Compare(min(len(b.Conflicts), 1), min(len(a.Conflicts), 1)), cmp.Compare(len(b.Files), len(a.Files)), strings.Compare(a.ID, b.ID))
	})
	return siblings
}

func (s *projectStore) handleSiblings(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	writeJSON(w, s.siblings(project, session))
}
