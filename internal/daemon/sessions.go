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

	"stile/internal/gitdeps"
)

const (
	sessionFileName = "session.json"
	slugMaxLength   = 40
	slugFallback    = "session"
	sessionIDBytes  = 3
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
}

type baseError struct {
	status  int
	message string
}

func (e *baseError) Error() string {
	return e.message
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

func (s *projectStore) saveSession(projectID string, session Session) error {
	dir, err := s.sessionDir(projectID, session.ID)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, sessionFileName), data, 0o600)
}

func (s *projectStore) getSession(projectID, sessionID string) (Session, error) {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return Session{}, err
	}
	data, err := os.ReadFile(filepath.Join(dir, sessionFileName))
	if err != nil {
		return Session{}, err
	}
	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return Session{}, fmt.Errorf("%s of session %q is corrupt: %w", sessionFileName, sessionID, err)
	}
	return session, nil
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
		session, err := s.getSession(projectID, entry.Name())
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
	projectDir, err := s.projectDir(project.ID)
	if err != nil {
		return Session{}, err
	}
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
		Branch:     "stile/" + id,
		BaseCommit: baseCommit,
		Worktree:   filepath.Join(projectDir, "worktrees", id),
		CreatedAt:  time.Now().UTC(),
	}

	if err := s.saveSession(project.ID, session); err != nil {
		return Session{}, err
	}
	if err := gitdeps.AddWorktree(project.Path, session.Worktree, session.Branch, baseCommit); err != nil {
		sessionDir, _ := s.sessionDir(project.ID, id)
		os.RemoveAll(sessionDir)
		return Session{}, err
	}
	return session, nil
}

func (s *projectStore) moveBase(project Project, session Session, ref string) (Session, error) {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()

	newBase, err := gitdeps.ResolveCommit(project.Path, ref)
	if err != nil {
		return Session{}, &baseError{http.StatusBadRequest, err.Error()}
	}
	if newBase == session.BaseCommit {
		return session, nil
	}

	branch, err := gitdeps.CurrentBranch(session.Worktree)
	if err != nil {
		return Session{}, &baseError{http.StatusConflict, fmt.Sprintf("the worktree is not on the shadow branch %q (it is on a detached HEAD, or it cannot be read): switch back to the shadow branch first, then run it again", session.Branch)}
	}
	if branch != session.Branch {
		return Session{}, &baseError{http.StatusConflict, fmt.Sprintf("the worktree is on branch %q, not the shadow branch %q: switch back to it first, then run it again", branch, session.Branch)}
	}

	ahead, err := gitdeps.CommitsAhead(session.Worktree, session.BaseCommit, session.Branch)
	if err != nil {
		return Session{}, err
	}
	if ahead > 0 {
		return Session{}, &baseError{http.StatusConflict, fmt.Sprintf("the shadow branch already has %d commit(s) of its own, and moving the base after that needs a rebase, which Stile does not do yet", ahead)}
	}

	dirty, err := gitdeps.HasUncommittedChanges(session.Worktree, ".")
	if err != nil {
		return Session{}, err
	}
	if dirty {
		return Session{}, &baseError{http.StatusConflict, "the worktree has uncommitted changes: discard or stash them first, then run it again"}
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
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(sessions)
}

func (s *projectStore) handleSetBase(w http.ResponseWriter, req *http.Request) {
	project, ok := s.projectFor(w, req)
	if !ok {
		return
	}

	sessionID := req.PathValue("session")
	session, err := s.getSession(project.ID, sessionID)
	switch {
	case err == nil:
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, errInvalidSessionID):
		http.NotFound(w, req)
		return
	default:
		log.Printf("reading session %q of project %q: %v", sessionID, project.ID, err)
		http.Error(w, "cannot read the session", http.StatusInternalServerError)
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

	updated, err := s.moveBase(project, session, ref)
	var refusal *baseError
	if errors.As(err, &refusal) {
		http.Error(w, refusal.message, refusal.status)
		return
	}
	if err != nil {
		log.Printf("moving the base of session %q in project %q: %v", sessionID, project.ID, err)
		http.Error(w, "cannot move the base: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(updated)
}
