package daemon

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"stile/internal/gitdeps"
	"stile/internal/ledger"
)

const (
	syncFileName = "sync.json"
	syncLockName = "sync.lock"
	syncUntested = "untested"
)

type TestReport struct {
	Summary string    `json:"summary"`
	At      time.Time `json:"at"`
	Tip     string    `json:"tip"`
}

type keptFiles struct {
	Ref       string   `json:"ref"`
	Files     []string `json:"files"`
	Restore   string   `json:"restore"`
	Cancelled bool     `json:"cancelled,omitempty"`
}

type droppedCommit struct {
	Subject string `json:"subject"`
	Had     bool   `json:"had,omitempty"`
}

type commitPair struct {
	Old string `json:"old"`
	New string `json:"new,omitempty"`
}

type syncRun struct {
	At       time.Time           `json:"at"`
	Branch   string              `json:"branch"`
	Tip      string              `json:"tip"`
	Base     string              `json:"base"`
	Upstream string              `json:"upstream"`
	Onto     string              `json:"onto"`
	Commits  []commitPair        `json:"commits,omitempty"`
	Changed  map[string][]string `json:"changed,omitempty"`
	Dropped  []droppedCommit     `json:"dropped,omitempty"`

	Expected   bool      `json:"expected,omitempty"`
	Waiting    *syncStop `json:"waiting,omitempty"`
	Conflicted []string  `json:"conflicted,omitempty"`
	Blind      bool      `json:"blind,omitempty"`
}

type syncRecord struct {
	Current  *syncRun    `json:"current,omitempty"`
	Done     []syncRun   `json:"done,omitempty"`
	Untested *Sync       `json:"untested,omitempty"`
	Report   *TestReport `json:"report,omitempty"`
	Kept     []keptFiles `json:"kept,omitempty"`
}

type behindStatus struct {
	Branch    string   `json:"branch"`
	Head      string   `json:"head"`
	Tip       string   `json:"tip"`
	Commits   int      `json:"commits"`
	Blocker   string   `json:"blocker,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
	upstream  string
}

type syncRequest struct {
	Tip    string `json:"tip"`
	Branch string `json:"branch"`
	Head   string `json:"head"`
}

type rebasePrediction struct {
	conflicts []string
	written   []string
}

var errStillUpdating = &requestError{http.StatusConflict, "an update of this session is still running: wait a moment, then try again"}

func (s *projectStore) syncPath(projectID, sessionID, name string) (string, error) {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

func (s *projectStore) readSync(projectID, sessionID string) (syncRecord, error) {
	var record syncRecord
	path, err := s.syncPath(projectID, sessionID, syncFileName)
	if err != nil {
		return record, err
	}
	_, err = readJSONFile(path, &record)
	return record, err
}

func (s *projectStore) writeSync(projectID, sessionID string, record syncRecord) error {
	path, err := s.syncPath(projectID, sessionID, syncFileName)
	if err != nil {
		return err
	}
	return writeJSONFile(path, record)
}

func (s *projectStore) untested(projectID, sessionID string) *Sync {
	record, err := s.readSync(projectID, sessionID)
	if err != nil {
		return nil
	}
	return record.Untested
}

func (r syncRecord) commitNow(id string) string {
	for _, run := range r.Done {
		if at := slices.IndexFunc(run.Commits, func(pair commitPair) bool { return pair.Old == id }); at >= 0 && run.Commits[at].New != "" {
			id = run.Commits[at].New
		}
	}
	return id
}

func (r syncRecord) tipNow(id string) string {
	for _, run := range r.Done {
		if id == run.Base {
			id = run.Onto
			continue
		}
		at := slices.IndexFunc(run.Commits, func(pair commitPair) bool { return pair.Old == id })
		if at < 0 {
			continue
		}
		id = run.Onto
		for _, pair := range slices.Backward(run.Commits[:at+1]) {
			if pair.New != "" {
				id = pair.New
				break
			}
		}
	}
	return id
}

func (r syncRecord) dropped(id string) bool {
	return slices.ContainsFunc(r.Done, func(run syncRun) bool {
		return slices.ContainsFunc(run.Commits, func(pair commitPair) bool { return pair.Old == id && pair.New == "" })
	})
}

func (r syncRecord) translate(reviews []Review) {
	for reviewIndex := range reviews {
		review := &reviews[reviewIndex]
		review.Tip = r.tipNow(review.Tip)
		for index := range review.Comments {
			comment := &review.Comments[index]
			if id, found := strings.CutPrefix(comment.Context, commitContext); found {
				comment.Context = commitContext + r.commitNow(id)
			}
			if comment.Reply != nil && comment.Reply.Commit != "" {
				comment.Reply.Commit = r.commitNow(comment.Reply.Commit)
			}
		}
	}
}

func (r syncRecord) changedIn(commitID string) map[string]bool {
	if len(r.Done) == 0 {
		return nil
	}
	return idSet(r.Done[len(r.Done)-1].Changed[commitID])
}

func (s *projectStore) holdSync(projectID, sessionID string) (*os.File, error) {
	path, err := s.syncPath(projectID, sessionID, syncLockName)
	if err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errStillUpdating
		}
		return nil, err
	}
	return file, nil
}

func emptied(file *os.File) *os.File {
	file.Truncate(0)
	file.Seek(0, io.SeekStart)
	return file
}

func saidIn(file *os.File) string {
	file.Seek(0, io.SeekStart)
	words, _ := io.ReadAll(file)
	lines := slices.DeleteFunc(strings.Split(string(words), "\n"), func(line string) bool {
		return strings.HasPrefix(line, "hint:") || strings.HasPrefix(line, "[detached HEAD ") || strings.HasPrefix(line, " ")
	})
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func (s *projectStore) syncBusy(projectID, sessionID string) bool {
	lock, err := s.holdSync(projectID, sessionID)
	if err != nil {
		return errors.Is(err, errStillUpdating)
	}
	lock.Close()
	return false
}

func (s *projectStore) recordStop(project Project, session Session, record syncRecord, seen bool) (bool, error) {
	stopped, _, err := gitdeps.RebaseStop(session.Worktree)
	if err != nil || stopped == "" {
		return false, err
	}
	head, err := gitdeps.ResolveCommit(session.Worktree, "HEAD")
	if err != nil {
		return false, err
	}
	record.Current.Waiting = &syncStop{Head: head, Commit: stopped}
	if seen {
		record.Current.Conflicted = []string{stopped}
	} else {
		record.Current.Blind = true
	}
	defer s.announceStanding(project.ID)
	return true, s.writeSync(project.ID, session.ID, record)
}

var errNotAborted = errors.New("git could not undo the rebase")

func (s *projectStore) putBack(project Project, session Session, record *syncRecord, lock *os.File, label string, changed func(origHead, head, snapshot string) ([]string, error)) error {
	run := record.Current
	_, origHead, midway, err := gitdeps.RebaseState(session.Worktree)
	if err != nil {
		return err
	}
	if !midway {
		origHead = run.Tip
	}
	snapshot, _, err := gitdeps.SnapshotWorktree(session.Worktree)
	if err != nil {
		return &requestError{http.StatusConflict, "Stile could not save the files first, so it left everything as it is: " + err.Error()}
	}
	head, err := gitdeps.ResolveCommit(session.Worktree, "HEAD")
	if err != nil {
		return err
	}
	ref := sessionRef(session.ID, fmt.Sprintf("pre-sync-%d-%s-%d", len(record.Done)+1, label, time.Now().UnixNano()))
	if _, err := pinTree(project.Path, ref, head, snapshot, "Stile: files of an update that was "+label); err != nil {
		return err
	}
	files, err := changed(origHead, head, snapshot)
	if err != nil {
		return err
	}
	keptBefore := record.Kept
	if len(files) > 0 {
		record.Kept = append(slices.Clip(keptBefore), keptFiles{Ref: ref, Files: files, Restore: restoreCommand(session.Worktree, ref, files), Cancelled: label == "cancelled"})
		if err := s.writeSync(project.ID, session.ID, *record); err != nil {
			return err
		}
	}
	forgetKept := func(failure error) error {
		if label != "cancelled" {
			return failure
		}
		record.Kept = keptBefore
		return errors.Join(failure, s.writeSync(project.ID, session.ID, *record))
	}
	if midway {
		if err := gitdeps.AbortRebase(session.Worktree, emptied(lock)); err != nil {
			return forgetKept(errNotAborted)
		}
		return gitdeps.UndoCheckout(session.Worktree, origHead, run.Onto)
	}

	if pinned, err := gitdeps.TreeID(project.Path, ref); err != nil || pinned != snapshot {
		return forgetKept(fmt.Errorf("the files were not saved at %s, so nothing was touched: %v", ref, err))
	}
	written, err := gitdeps.ChangedFiles(session.Worktree, run.Tip, head)
	if err != nil {
		return err
	}
	hidden, err := hiddenByGit(session.Worktree, written)
	if err != nil {
		return err
	}
	if hidden != "" {
		return forgetKept(&requestError{http.StatusConflict, fmt.Sprintf("Not cancelled: putting the branch back would overwrite %s: move it out of the worktree, then cancel again.", hidden)})
	}
	if err := gitdeps.ForceCheckout(session.Worktree, session.Branch, emptied(lock)); err != nil {
		return forgetKept(errNotAborted)
	}
	return nil
}

func (s *projectStore) settleSync(project Project, session *Session) error {
	record, err := s.readSync(project.ID, session.ID)
	if err != nil || record.Current == nil || waitingRun(project, *session, record) != nil {
		return nil
	}
	running, err := s.holdSync(project.ID, session.ID)
	if err != nil {
		return err
	}
	running.Close()
	defer s.applyLocks.lock(project.ID)()
	defer s.lockSession(project.ID, session.ID)()
	lock, err := s.holdSync(project.ID, session.ID)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := s.finishSync(project, session.ID, lock); err != nil {
		return err
	}
	fresh, err := s.getSession(project.ID, session.ID)
	if err == nil {
		*session = fresh
	}
	return err
}

func (s *projectStore) settleSyncs() {
	folders, _ := os.ReadDir(s.dir)
	for _, folder := range folders {
		project, err := s.get(folder.Name())
		if err != nil {
			continue
		}
		sessions, err := s.listSessions(project.ID)
		if err != nil {
			log.Printf("looking for unfinished updates in %q: %v", project.ID, err)
		}
		for index := range sessions {
			if err := s.settleSync(project, &sessions[index]); err != nil {
				log.Printf("finishing the update of session %q: %v", sessions[index].ID, err)
			}
		}
	}
}

func (s *projectStore) finishSync(project Project, sessionID string, lock *os.File) error {
	record, err := s.readSync(project.ID, sessionID)
	if err != nil || record.Current == nil {
		return err
	}
	run := *record.Current
	session, err := s.getSession(project.ID, sessionID)
	if err != nil {
		return err
	}
	forget := func() error {
		record.Current = nil
		if err := s.writeSync(project.ID, sessionID, record); err != nil {
			return err
		}
		s.announceStanding(project.ID)
		return nil
	}
	if waitingRun(project, session, record) != nil {
		return nil
	}
	if _, err := os.Stat(session.Worktree); err == nil {
		onto, origHead, found, err := gitdeps.RebaseState(session.Worktree)
		if err != nil {
			return nil
		}
		ours := false
		if found && onto == run.Onto {
			if ours, err = gitdeps.Contains(project.Path, run.Tip, origHead); err != nil {
				return err
			}
		}
		if ours {
			if run.Expected {
				if recorded, err := s.recordStop(project, session, record, false); err != nil || recorded {
					return err
				}
			}
			held, err := gitdeps.ExistingGitPath(session.Worktree, "index.lock")
			if err != nil {
				return err
			}
			if held != "" {
				return &requestError{http.StatusConflict, fmt.Sprintf("an update of this session was interrupted: if no git command is running in its worktree, delete %s, then reload the page", held)}
			}
			err = s.putBack(project, session, &record, lock, "interrupted", func(origHead, head, _ string) ([]string, error) {
				return changedMidway(session.Worktree, run, origHead, head)
			})
			if errors.Is(err, errNotAborted) {
				return &requestError{http.StatusConflict, fmt.Sprintf("an update of this session was interrupted and git could not undo it: fix what git says, then reload the page. git said: %s", saidIn(lock))}
			}
			if err != nil {
				return err
			}
			return forget()
		}
	}
	tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
	if err != nil {
		return nil
	}
	updated, err := gitdeps.Contains(project.Path, run.Onto, tip)
	if err != nil {
		return err
	}
	untouched, err := gitdeps.Contains(project.Path, run.Tip, tip)
	if err != nil {
		return err
	}
	fastForward, err := gitdeps.Contains(project.Path, run.Tip, run.Onto)
	if err != nil {
		return err
	}
	if !updated || untouched && !fastForward {
		return forget()
	}
	if run.Waiting != nil {
		record.Current.Blind, record.Current.Waiting = true, nil
	}
	return s.carryOver(project, session, record, tip)
}

func changedMidway(worktree string, run syncRun, origHead, head string) ([]string, error) {
	files, err := gitdeps.EditedDuringRebase(worktree, run.Onto, origHead)
	if err != nil {
		return nil, err
	}
	sources, err := gitdeps.SourceCommits(worktree, run.Base, origHead)
	if err != nil {
		return nil, err
	}
	stopped, err := gitdeps.SourceCommits(worktree, run.Onto, head)
	if err != nil {
		return nil, err
	}
	for _, commit := range stopped {
		if slices.ContainsFunc(sources, func(source gitdeps.SourceCommit) bool { return sameCommit(source, commit) }) {
			continue
		}
		made, err := gitdeps.ChangedFiles(worktree, commit.ID+"^", commit.ID)
		if err != nil {
			return nil, err
		}
		files = append(files, made...)
	}
	slices.Sort(files)
	return slices.Compact(files), nil
}

func restoreCommand(worktree, ref string, files []string) string {
	quoted := func(text string) string { return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'" }
	command := fmt.Sprintf("git -C %s --literal-pathspecs restore --source=%s --", quoted(worktree), ref)
	for _, file := range files {
		command += " " + quoted(file)
	}
	return command
}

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

func syncUpstream(project Project, session Session, applied applications, tip, head string) appliedState {
	if len(applied) > 0 && applied[len(applied)-1].Tip == "" {
		return appliedState{from: session.BaseCommit}
	}
	return applied.state(project.Path, session, tip, head)
}

func (s *projectStore) behind(project Project, session Session) (*behindStatus, error) {
	if s.waiting(project, session) != nil {
		return nil, nil
	}
	head, err := gitdeps.HeadCommit(project.Path)
	if err != nil {
		return nil, err
	}
	tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
	if err != nil {
		return nil, err
	}
	missing, err := gitdeps.CommitsAhead(project.Path, tip, head)
	if err != nil || missing == 0 {
		return nil, err
	}
	applied, err := s.settleApplied(project, session.ID)
	if err != nil {
		return nil, err
	}
	for _, application := range applied {
		for _, commit := range application.Commits {
			if gitdeps.IsAncestor(project.Path, commit, head) && !gitdeps.IsAncestor(project.Path, commit, tip) {
				missing--
			}
		}
	}
	if missing <= 0 {
		return nil, nil
	}
	status := &behindStatus{Branch: "your checkout", Head: head, Tip: tip, Commits: missing}
	branch, branchErr := gitdeps.CurrentBranch(project.Path)
	if branchErr == nil {
		status.Branch = branch
	}
	state := syncUpstream(project, session, applied, tip, head)
	status.upstream = state.from
	elsewhere, err := applied.onAnotherBranch(project.Path, session, head)
	if err != nil {
		return nil, err
	}

	if version, err := gitdeps.DetectVersion(); err != nil || !version.AtLeast(2, 40) {
		status.Blocker = "Updating needs git 2.40 or newer: upgrade git, then run `stile doctor`."
		return status, nil
	}
	if branchErr != nil {
		status.Blocker = "Your checkout is not on a branch: check out the branch this session should follow."
		return status, nil
	}
	operation, err := gitdeps.OperationInProgress(project.Path)
	if err != nil {
		return nil, err
	}
	switch {
	case operation != "":
		status.Blocker = fmt.Sprintf("Your checkout is in the middle of %s: finish or abort it first.", operation)
		return status, nil
	case !gitdeps.IsAncestor(project.Path, session.BaseCommit, head):
		status.Blocker = fmt.Sprintf("%s does not contain the commit this session started from: check out the branch it came from.", status.Branch)
		return status, nil
	case !gitdeps.IsAncestor(project.Path, session.BaseCommit, tip):
		status.Blocker = fmt.Sprintf("%s no longer starts from its base %.7s, so Stile cannot tell which commits are the session's: put the branch back on it.", session.Branch, session.BaseCommit)
		return status, nil
	case elsewhere != "":
		status.Blocker = fmt.Sprintf("The commits Stile applied are on %s, not on %s: check out %s, or merge it into %s, then update.", elsewhere, status.Branch, elsewhere, status.Branch)
		return status, nil
	case state.rewritten:
		status.Blocker = rewrittenBlocker(applied, session)
		return status, nil
	}
	commits, err := gitdeps.BranchCommits(project.Path, session.BaseCommit, tip)
	if err != nil {
		return nil, err
	}
	if merge := slices.IndexFunc(commits, func(commit gitdeps.BranchCommit) bool { return commit.Merge }); merge >= 0 {
		status.Blocker = fmt.Sprintf("Commit %.7s is a merge, which Stile cannot carry over: go on without updating, or start a new session.", commits[merge].ID)
		return status, nil
	}

	predicted, err := s.predictSync(mergeInput{repo: project.Path, base: status.upstream, onto: head, tip: tip})
	if err != nil {
		return nil, err
	}
	status.Conflicts = predicted.conflicts
	status.Blocker, err = s.syncBlocker(project, session, predicted.written)
	return status, err
}

func (s *projectStore) syncBlocker(project Project, session Session, written []string) (string, error) {
	if s.readActivity(project.ID, session.ID).current().State == StateWorking {
		return "The agent is at work: wait until it is done. If none is running, run `stile work done` in the worktree.", nil
	}
	lock, err := gitdeps.ExistingGitPath(session.Worktree, "index.lock")
	if err != nil {
		return "", err
	}
	if lock != "" {
		return fmt.Sprintf("Another git command is working in the worktree: wait for it, or delete %s if none is running.", lock), nil
	}
	operation, err := gitdeps.OperationOrBisect(session.Worktree)
	if err != nil {
		return "", err
	}
	if operation != "" {
		return fmt.Sprintf("The worktree is in the middle of %s: finish or abort it first.", operation), nil
	}
	if branch, err := gitdeps.CurrentBranch(session.Worktree); err != nil || branch != session.Branch {
		return fmt.Sprintf("The worktree is not on %s: run `git switch %s` in it.", session.Branch, session.Branch), nil
	}
	hidden, flag, err := gitdeps.HiddenFromStatus(session.Worktree)
	if err != nil {
		return "", err
	}
	if hidden != "" {
		return fmt.Sprintf("git is told not to look for changes in %s: run `git update-index %s '%s'` in the worktree.", hidden, flag, hidden), nil
	}
	changed, _, err := gitdeps.WorktreeChanges(session.Worktree)
	if err != nil {
		return "", err
	}
	if len(changed) > 0 {
		return fmt.Sprintf("The worktree has uncommitted or untracked files, such as %s: have the agent commit them, or delete them.", changed[0]), nil
	}
	draft, reviews, err := s.readReviewState(project.ID, session.ID)
	if err != nil {
		return "", err
	}
	if len(draft.Comments) > 0 || draft.Overall != "" {
		return "You have comments that are not sent: submit or delete them first.", nil
	}
	if open := slices.IndexFunc(reviews, func(review Review) bool { return review.Done == nil }); open >= 0 {
		return fmt.Sprintf("Review %d is still open: the agent has to answer and close it first.", reviews[open].Number), nil
	}
	inTheWay, err := hiddenByGit(session.Worktree, written)
	if err != nil {
		return "", err
	}
	if inTheWay != "" {
		return fmt.Sprintf("The update would overwrite %s, which git ignores: move it out of the worktree first.", inTheWay), nil
	}
	return "", nil
}

func (s *projectStore) bringUpToDate(project Project, sessionID string, request syncRequest) error {
	defer s.applyLocks.lock(project.ID)()
	defer s.lockSession(project.ID, sessionID)()

	refuse := func(format string, values ...any) error {
		return &requestError{http.StatusConflict, "Not updated: " + fmt.Sprintf(format, values...)}
	}
	if s.serving.Err() != nil {
		return refuse("Stile is stopping: run `stile open`, then try again.")
	}
	lock, err := s.holdSync(project.ID, sessionID)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := s.finishSync(project, sessionID, lock); err != nil {
		return err
	}
	session, err := s.getSession(project.ID, sessionID)
	if err != nil {
		return err
	}
	if session.Archived != nil {
		return errArchived
	}
	if s.waiting(project, session) != nil {
		return errMidSync
	}
	refs := refsOf(project)
	if found := s.inspect(project, session, refs); found.Refusal() != nil {
		return refuse("this session is damaged (%s). Fix that first.", strings.TrimSuffix(found.Damaged, "."))
	}

	status, err := s.behind(project, session)
	if err != nil {
		return err
	}
	if status == nil {
		return refuse("your branch has no commits that this session lacks.")
	}
	moved := refuse("%s or the session changed since you looked: check the page again.", status.Branch)
	switch {
	case request.Tip != status.Tip || request.Branch != status.Branch || request.Head != status.Head:
		return moved
	case status.Blocker != "":
		return refuse("%s", status.Blocker)
	}
	if err := gitdeps.CheckCommitter(project.Path); err != nil {
		return nothingChanged("git does not know who you are: set user.name and user.email with `git config`, then try again", err)
	}

	record, err := s.readSync(project.ID, session.ID)
	if err != nil {
		return err
	}
	run := syncRun{At: time.Now().UTC(), Branch: status.Branch, Tip: status.Tip, Base: session.BaseCommit, Upstream: status.upstream, Onto: status.Head, Expected: len(status.Conflicts) > 0}
	record.Current = &run
	if err := s.writeSync(project.ID, session.ID, record); err != nil {
		return nothingChanged("Stile could not record the update first: "+err.Error(), nil)
	}
	if err := gitdeps.UpdateRef(project.Path, sessionRef(session.ID, fmt.Sprintf("pre-sync-%d", len(record.Done)+1)), run.Tip); err != nil {
		return nothingChanged("Stile could not keep the old commits first", err)
	}
	if tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch); err != nil || tip != run.Tip {
		record.Current = nil
		return errors.Join(s.writeSync(project.ID, session.ID, record), moved)
	}

	keptBefore := len(record.Kept)
	failed := gitdeps.Rebase(session.Worktree, run.Onto, run.Upstream, emptied(lock))
	said, conflicted := saidIn(lock), failed != nil && gitdeps.HasUnmergedFiles(session.Worktree)
	if run.Expected && failed != nil {
		if recorded, err := s.recordStop(project, session, record, true); err != nil || recorded {
			return err
		}
	}
	if err := s.finishSync(project, session.ID, lock); err != nil {
		return err
	}
	tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
	if err != nil || tip != run.Tip && gitdeps.IsAncestor(project.Path, run.Onto, tip) {
		return err
	}
	if _, _, midway, err := gitdeps.RebaseState(session.Worktree); tip == run.Tip && err == nil && !midway {
		if err := gitdeps.UndoCheckout(session.Worktree, run.Tip, run.Onto); err != nil {
			return &gitFailure{Message: fmt.Sprintf("The update stopped part way: run `git status` in %s before anything else.", session.Worktree), Output: said + "\n" + err.Error()}
		}
	}
	if record, err = s.readSync(project.ID, session.ID); err != nil {
		return err
	}
	if len(record.Kept) > keptBefore {
		kept := record.Kept[len(record.Kept)-1]
		return &gitFailure{Message: fmt.Sprintf("Not updated: files in the worktree changed while the update ran, so it was undone. They are kept at %s. Bring them back with: %s", kept.Ref, kept.Restore), Output: said}
	}
	cause := "git would not replay the commits, so clear what it names, then try again"
	switch {
	case conflicted:
		cause = "git hit a conflict that Stile did not predict, so the update was undone"
	case errors.Is(failed, gitdeps.ErrTooSlow):
		cause = "git did not finish in time, so the update was undone"
	}
	return nothingChanged(cause, errors.New(said))
}

func (s *projectStore) reportTested(project Project, session Session, summary string) (TestReport, error) {
	defer s.lockSession(project.ID, session.ID)()

	summary, err := cleanText(summary, "the summary")
	if err != nil {
		return TestReport{}, err
	}
	record, err := s.readSync(project.ID, session.ID)
	if err != nil {
		return TestReport{}, err
	}
	if waitingRun(project, session, record) != nil {
		return TestReport{}, errMidSync
	}
	if record.Untested == nil {
		return TestReport{}, &requestError{http.StatusConflict, "this session is not waiting for a re-test, so there is nothing to report"}
	}
	tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
	if err != nil {
		return TestReport{}, err
	}
	record.Untested, record.Report = nil, &TestReport{Summary: summary, At: time.Now().UTC(), Tip: tip}
	return *record.Report, s.writeSync(project.ID, session.ID, record)
}

func (s *projectStore) handleSync(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request syncRequest
	if !readJSON(w, req, &request) {
		return
	}
	if err := s.bringUpToDate(project, session.ID, request); err != nil {
		writeFailure(w, err, "bring the session up to date")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *projectStore) handleSyncDone(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request struct {
		Summary string `json:"summary"`
	}
	if !readJSON(w, req, &request) {
		return
	}
	report, err := s.reportTested(project, session, request.Summary)
	if err != nil {
		writeFailure(w, err, "record the report")
		return
	}
	s.announceStanding(project.ID)
	writeJSON(w, report)
}
