package daemon

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"stile/internal/gitdeps"
)

const (
	sessionFileName = "session.json"
	slugMaxLength   = 40
	slugFallback    = "session"
	sessionIDBytes  = 3
)

var slugSeparators = regexp.MustCompile(`[^a-z0-9]+`)

type Session struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Branch     string `json:"branch"`
	BaseCommit string `json:"base_commit"`
	Worktree   string `json:"worktree"`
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
	}

	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return Session{}, err
	}
	sessionDir := filepath.Join(projectDir, "sessions", id)
	if err := os.MkdirAll(sessionDir, 0o700); err != nil {
		return Session{}, err
	}
	if err := os.WriteFile(filepath.Join(sessionDir, sessionFileName), data, 0o600); err != nil {
		os.RemoveAll(sessionDir)
		return Session{}, err
	}

	if err := gitdeps.AddWorktree(project.Path, session.Worktree, session.Branch, baseCommit); err != nil {
		os.RemoveAll(sessionDir)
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
