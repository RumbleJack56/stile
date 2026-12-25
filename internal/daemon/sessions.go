package daemon

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"stile/internal/gitdeps"
	"stile/internal/ledger"
)

const (
	sessionFileName = "session.json"
	slugMaxLength   = 40
	slugFallback    = "session"
	sessionIDBytes  = 3
	maxTitle        = 200
	leftOutListed   = 3
)

var (
	slugSeparators      = regexp.MustCompile(`[^a-z0-9]+`)
	sessionIDPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	errInvalidSessionID = errors.New("session id must be lowercase letters, digits and '-'")
)

type Session struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Branch     string    `json:"branch"`
	BaseCommit string    `json:"base_commit"`
	Worktree   string    `json:"worktree"`
	CreatedAt  time.Time `json:"created_at,omitzero"`
	Brief      string    `json:"brief,omitempty"`
	Archived   *Archive  `json:"archived,omitempty"`
}

const uncommittedSelection = "uncommitted"

type commitSummary struct {
	gitdeps.BranchCommit
	Added   int  `json:"added"`
	Removed int  `json:"removed"`
	Large   bool `json:"large"`
	Left    *int `json:"left,omitempty"`
	Applied bool `json:"applied,omitempty"`
}

type uncommittedSummary struct {
	Files   int    `json:"files"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Large   bool   `json:"large"`
	Error   string `json:"error,omitempty"`
	LeftOut
}

type LeftOut struct {
	LeftOutPaths []string `json:"left_out,omitempty"`
	LeftOutCount int      `json:"left_out_count,omitempty"`
}

func firstLeftOut(paths []string) LeftOut {
	return LeftOut{LeftOutPaths: paths[:min(len(paths), leftOutListed)], LeftOutCount: len(paths)}
}

type sessionDetail struct {
	Session
	CommitsAhead int                 `json:"commits_ahead"`
	Commits      []commitSummary     `json:"commits"`
	Uncommitted  uncommittedSummary  `json:"uncommitted"`
	Selected     string              `json:"selected"`
	Commit       *gitdeps.Commit     `json:"commit"`
	Hunks        []reviewHunk        `json:"hunks"`
	FileChanges  []ledger.FileChange `json:"file_changes"`
	Draft        Draft               `json:"draft"`
	Reviews      []Review            `json:"reviews"`
	Activity     Activity            `json:"activity"`
	Sync         *Sync               `json:"sync,omitempty"`
	Damage
}

type SessionListItem struct {
	Session
	Activity   Activity  `json:"activity"`
	LastActive time.Time `json:"last_active,omitzero"`
	Sync       *Sync     `json:"sync,omitempty"`
	Damage
}

func (s *projectStore) listItems(project Project, sessions []Session) []SessionListItem {
	activities := make([]Activity, len(sessions))
	for index, session := range sessions {
		activities[index] = s.readActivity(project.ID, session.ID)
	}
	activities, _ = currentActivities(activities...)
	refs, _ := gitdeps.SessionRefs(project.Path)
	items := make([]SessionListItem, len(sessions))
	for index, session := range sessions {
		activity := activities[index]
		item := SessionListItem{Session: session, Activity: activity, LastActive: session.CreatedAt, Damage: s.inspect(project, session, refs)}
		needed, _ := s.standingOf(project, session, item.Damage, refs, false)
		item.Sync = s.syncOf(project, session, needed, refs)
		if item.Damaged != "" {
			item.Archived = nil
		}
		for _, moment := range []time.Time{activity.Since, activity.LastSeen} {
			if moment.After(item.LastActive) {
				item.LastActive = moment
			}
		}
		items[index] = item
	}
	return items
}

func slugify(title string) string {
	slug := slugSeparators.ReplaceAllString(strings.ToLower(title), "-")
	slug = strings.Trim(slug, "-")
	if len(slug) > slugMaxLength {
		slug = strings.TrimRight(slug[:slugMaxLength], "-")
	}
	if slug == "" {
		return slugFallback
	}
	return slug
}

func (s *projectStore) sessionDir(projectID, sessionID string) (string, error) {
	projectDir, err := s.projectDir(projectID)
	if err != nil {
		return "", err
	}
	if !sessionIDPattern.MatchString(sessionID) {
		return "", fmt.Errorf("%w, got %q", errInvalidSessionID, sessionID)
	}
	return filepath.Join(projectDir, "sessions", sessionID), nil
}

type unreadableFile struct {
	path  string
	cause error
}

func (u *unreadableFile) Error() string {
	return fmt.Sprintf("cannot read %s: %v", u.path, u.cause)
}

func writeJSONFile(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(path, data, true)
}

func replaceFile(path string, data []byte, synced bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if synced {
		err = errors.Join(err, file.Sync())
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil || !synced {
		return err
	}
	folder, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(folder.Sync(), folder.Close())
}

func readJSONFile(path string, into any) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, &unreadableFile{path, err}
	}
	if err := json.Unmarshal(data, into); err != nil {
		return true, &unreadableFile{path, err}
	}
	return true, nil
}

func (s *projectStore) saveSession(projectID string, session Session) error {
	dir, err := s.sessionDir(projectID, session.ID)
	if err != nil {
		return err
	}
	return writeJSONFile(filepath.Join(dir, sessionFileName), session)
}

func (s *projectStore) getSession(projectID, sessionID string) (Session, error) {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return Session{}, err
	}
	path := filepath.Join(dir, sessionFileName)
	var session Session
	found, err := readJSONFile(path, &session)
	if err != nil {
		return Session{}, err
	}
	if !found {
		return Session{}, fmt.Errorf("%s: %w", path, fs.ErrNotExist)
	}
	return session, nil
}

func (s *projectStore) findSession(projectID, sessionID string) (Session, error) {
	session, err := s.getSession(projectID, sessionID)
	if err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, errInvalidSessionID) {
		return session, err
	}
	return Session{ID: sessionID, Title: sessionID, Worktree: s.worktreePath(projectID, sessionID)}, nil
}

func (s *projectStore) worktreePath(projectID, sessionID string) string {
	return filepath.Join(s.dir, projectID, "worktrees", sessionID)
}

func (s *projectStore) listSessions(projectID string) ([]Session, error) {
	projectDir, err := s.projectDir(projectID)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(projectDir, "sessions"))
	if errors.Is(err, fs.ErrNotExist) {
		return []Session{}, nil
	}
	if err != nil {
		return nil, err
	}

	sessions := []Session{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		session, err := s.findSession(projectID, entry.Name())
		if err != nil {
			log.Printf("skipping session %q of project %q: %v", entry.Name(), projectID, err)
			continue
		}
		sessions = append(sessions, session)
	}
	slices.SortFunc(sessions, func(a, b Session) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), strings.Compare(a.ID, b.ID))
	})
	return sessions, nil
}

func (s *projectStore) createSession(project Project, title string) (Session, error) {
	baseCommit, err := gitdeps.HeadCommit(project.Path)
	if err != nil {
		return Session{}, err
	}

	suffix := make([]byte, sessionIDBytes)
	if _, err := rand.Read(suffix); err != nil {
		return Session{}, err
	}
	id := slugify(title) + "-" + hex.EncodeToString(suffix)
	session := Session{
		ID:         id,
		Title:      title,
		Branch:     sessionBranchPrefix + id,
		BaseCommit: baseCommit,
		Worktree:   s.worktreePath(project.ID, id),
		CreatedAt:  time.Now().UTC(),
	}

	if err := gitdeps.AddWorktree(project.Path, session.Worktree, session.Branch, baseCommit); err != nil {
		return Session{}, err
	}
	dir, _ := s.sessionDir(project.ID, id)
	staged := filepath.Join(filepath.Dir(dir), ".new-"+id)
	if err := writeJSONFile(filepath.Join(staged, sessionFileName), session); err != nil {
		return Session{}, err
	}
	return session, os.Rename(staged, dir)
}

func (s *projectStore) moveBase(project Project, sessionID, ref string) (Session, error) {
	defer s.lockSession(project.ID, sessionID)()

	session, err := s.getSession(project.ID, sessionID)
	if err != nil {
		return Session{}, err
	}
	newBase, err := gitdeps.ResolveCommit(project.Path, ref)
	if err != nil {
		return Session{}, &requestError{http.StatusBadRequest, err.Error()}
	}
	if newBase == session.BaseCommit {
		return session, nil
	}

	if s.waiting(project, session) != nil {
		return Session{}, errMidSync
	}
	branch, err := gitdeps.CurrentBranch(session.Worktree)
	if err != nil {
		return Session{}, &requestError{http.StatusConflict, fmt.Sprintf("the worktree is not on the shadow branch %q (it is on a detached HEAD, or it cannot be read): switch back to the shadow branch first, then run it again", session.Branch)}
	}
	if branch != session.Branch {
		return Session{}, &requestError{http.StatusConflict, fmt.Sprintf("the worktree is on branch %q, not the shadow branch %q: switch back to it first, then run it again", branch, session.Branch)}
	}

	ahead, err := gitdeps.CommitsAhead(session.Worktree, session.BaseCommit, session.Branch)
	if err != nil {
		return Session{}, err
	}
	if ahead > 0 {
		return Session{}, &requestError{http.StatusConflict, fmt.Sprintf("the shadow branch already has %d commit(s) of its own, and moving the base after that needs a rebase. If your branch moved on, the human can press \"Bring up to date\" on the session page", ahead)}
	}

	dirty, err := gitdeps.HasUncommittedChanges(session.Worktree, ".")
	if err != nil {
		return Session{}, err
	}
	if dirty {
		return Session{}, &requestError{http.StatusConflict, "the worktree has uncommitted changes: discard or stash them first, then run it again"}
	}

	oldBase := session.BaseCommit
	if err := gitdeps.ResetHard(session.Worktree, newBase); err != nil {
		return Session{}, err
	}
	session.BaseCommit = newBase
	if err := s.saveSession(project.ID, session); err != nil {
		gitdeps.ResetHard(session.Worktree, oldBase)
		return Session{}, err
	}
	return session, nil
}

func uncommittedHunks(snapshot gitdeps.Snapshot, generated map[string]bool) ([]reviewHunk, []ledger.FileChange, error) {
	patch, err := snapshot.Patch(ledger.ContextLines, ledger.SectionStart.String())
	if err != nil {
		return nil, nil, err
	}
	derived, err := ledger.Derive(patch, generated)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the uncommitted changes: %w", err)
	}
	return withAnnotations(derived.Hunks, nil), derived.FileChanges, nil
}

func (s *projectStore) viewHunks(project Project, session Session, selection string) ([]reviewHunk, error) {
	if selection == uncommittedSelection {
		snapshot, err := gitdeps.ViewWorktree(session.Worktree)
		if err != nil {
			return nil, err
		}
		defer snapshot.Close()
		hunks, _, err := uncommittedHunks(snapshot, nil)
		return hunks, err
	}
	hunks, _, err := s.commitHunks(project, session, gitdeps.BranchCommit{ID: selection}, nil)
	return hunks, err
}

func (s *projectStore) describeSession(project Project, session Session, selection string) (sessionDetail, error) {
	detail := sessionDetail{Session: session, Commits: []commitSummary{}, Hunks: []reviewHunk{}, FileChanges: []ledger.FileChange{}, Activity: s.readActivity(project.ID, session.ID).current()}

	refs, _ := gitdeps.SessionRefs(project.Path)
	detail.Damage = s.inspect(project, session, refs)
	needed, _ := s.standingOf(project, session, detail.Damage, refs, false)
	detail.Sync = needed
	if detail.Refusal() != nil {
		detail.Draft, detail.Reviews = Draft{Comments: []Comment{}}, []Review{}
		return detail, nil
	}

	var err error
	if detail.Draft, detail.Reviews, err = s.readReviewState(project.ID, session.ID); err != nil {
		return sessionDetail{}, err
	}
	synced, err := s.readSync(project.ID, session.ID)
	if err != nil {
		return sessionDetail{}, err
	}
	synced.translate(detail.Reviews)
	detail.Sync = s.syncOf(project, session, needed, refs)

	commits, err := gitdeps.BranchCommits(project.Path, session.BaseCommit, session.ref())
	if err != nil {
		return sessionDetail{}, err
	}
	detail.CommitsAhead = len(commits)

	var uncommitted []gitdeps.FileLines
	var snapshot gitdeps.Snapshot
	var snapshotErr error
	if session.Archived == nil {
		snapshot, snapshotErr = gitdeps.ViewWorktree(session.Worktree)
		defer snapshot.Close()
		if snapshotErr == nil {
			uncommitted, snapshotErr = snapshot.FileLines()
		}
	} else if selection == uncommittedSelection {
		selection = ""
	}
	generated, err := findGenerated(project, session, append(filesOf(commits), uncommitted...))
	if err != nil {
		return sessionDetail{}, err
	}
	accepted, _, err := s.readAccepted(project.ID, session.ID)
	if err != nil {
		return sessionDetail{}, err
	}
	applied, err := s.settleApplied(project, session.ID)
	if err != nil {
		return sessionDetail{}, err
	}
	waiting := len(applied.unapplied(project.Path, session, commits))
	for position, commit := range commits {
		summary := summarizeCommit(commit, generated)
		if summary.Applied = position >= waiting; summary.Applied {
			detail.Commits = append(detail.Commits, summary)
			continue
		}
		derived, err := s.hunks.derive(project.Path, commit, generated)
		if err != nil {
			return sessionDetail{}, err
		}
		summary.Left = changesLeft(derived, accepted[commit.ID])
		detail.Commits = append(detail.Commits, summary)
	}
	added, removed := countedLines(uncommitted, generated)
	detail.Uncommitted = uncommittedSummary{Files: len(uncommitted) + len(snapshot.LeftOut), Added: added, Removed: removed, Large: ledger.IsLargeCommit(added, removed), LeftOut: firstLeftOut(snapshot.LeftOut)}
	if snapshotErr != nil {
		log.Printf("reading the uncommitted changes of session %q: %v", session.ID, snapshotErr)
		detail.Uncommitted.Error = snapshotErr.Error()
	}

	listed := func(id string) bool {
		return slices.ContainsFunc(commits, func(commit gitdeps.BranchCommit) bool { return commit.ID == id })
	}
	if now := synced.commitNow(selection); !listed(selection) && listed(now) {
		selection = now
	}
	if !listed(selection) && synced.dropped(selection) {
		selection = ""
	}

	switch {
	case selection == uncommittedSelection:
		if snapshotErr != nil {
			return sessionDetail{}, snapshotErr
		}
		detail.Selected = uncommittedSelection
	case selection != "":
		if !listed(selection) {
			return sessionDetail{}, &requestError{http.StatusNotFound, fmt.Sprintf("this session has no commit %q on its branch", selection)}
		}
		detail.Selected = selection
	case snapshotErr == nil && detail.Uncommitted.Files > 0:
		detail.Selected = uncommittedSelection
	case len(commits) > 0:
		detail.Selected = commits[0].ID
	default:
		return detail, nil
	}

	if detail.Selected != uncommittedSelection {
		shown := commits[slices.IndexFunc(commits, func(commit gitdeps.BranchCommit) bool { return commit.ID == detail.Selected })]
		commit := shown.Commit()
		detail.Commit = &commit
		detail.Hunks, detail.FileChanges, err = s.commitHunks(project, session, shown, generated)
		return detail, err
	}

	detail.Hunks, detail.FileChanges, err = uncommittedHunks(snapshot, generated)
	return detail, err
}

func (s *projectStore) sessionFor(w http.ResponseWriter, req *http.Request, project Project) (Session, bool) {
	sessionID := req.PathValue("session")
	session, err := s.findSession(project.ID, sessionID)
	switch {
	case err == nil:
		if command := req.Header.Get(agentHeader); command != "" {
			s.touchActivity(project.ID, session.ID)
			s.logCall(project.ID, session.ID, command)
		}
		return session, true
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, errInvalidSessionID):
		http.NotFound(w, req)
	default:
		log.Printf("reading session %q of project %q: %v", sessionID, project.ID, err)
		http.Error(w, "cannot read the session", http.StatusInternalServerError)
	}
	return Session{}, false
}

func (s *projectStore) handleSession(w http.ResponseWriter, req *http.Request) {
	project, ok := s.projectFor(w, req)
	if !ok {
		return
	}
	session, ok := s.sessionFor(w, req, project)
	if !ok {
		return
	}

	if err := s.settleSync(project, &session); err != nil && err != errStillUpdating {
		writeFailure(w, err, "read the session")
		return
	}
	detail, err := s.describeSession(project, session, req.URL.Query().Get("commit"))
	if err != nil {
		writeFailure(w, err, "read the session's commits")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(detail)
}

func (s *projectStore) handleCreateSession(w http.ResponseWriter, req *http.Request) {
	project, ok := s.projectFor(w, req)
	if !ok {
		return
	}

	var request struct {
		Title string `json:"title"`
	}
	if !readJSON(w, req, &request) {
		return
	}
	title := strings.TrimSpace(request.Title)
	if title == "" {
		http.Error(w, "invalid session: title is required", http.StatusBadRequest)
		return
	}
	if utf8.RuneCountInString(title) > maxTitle {
		http.Error(w, fmt.Sprintf("invalid session: the title is limited to %d characters", maxTitle), http.StatusBadRequest)
		return
	}

	session, err := s.createSession(project, title)
	if err != nil {
		log.Printf("creating a session in project %q: %v", project.ID, err)
		http.Error(w, "cannot create the session: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(session)
}

func (s *projectStore) handleListSessions(w http.ResponseWriter, req *http.Request) {
	project, ok := s.projectFor(w, req)
	if !ok {
		return
	}
	sessions, err := s.listSessions(project.ID)
	if err != nil {
		log.Printf("listing the sessions of project %q: %v", project.ID, err)
		http.Error(w, "cannot list the sessions", http.StatusInternalServerError)
		return
	}
	for index := range sessions {
		if err := s.settleSync(project, &sessions[index]); err != nil {
			log.Printf("finishing the update of session %q: %v", sessions[index].ID, err)
		}
	}
	writeJSON(w, s.listItems(project, sessions))
}

func (s *projectStore) handleSetBase(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}

	var request struct {
		Ref string `json:"ref"`
	}
	if !readJSON(w, req, &request) {
		return
	}
	ref := strings.TrimSpace(request.Ref)
	if ref == "" || strings.HasPrefix(ref, "-") {
		http.Error(w, "invalid base: ref is required and must not start with '-'", http.StatusBadRequest)
		return
	}

	updated, err := s.moveBase(project, session.ID, ref)
	if err != nil {
		writeFailure(w, err, "move the base")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(updated)
}
