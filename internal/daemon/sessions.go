package daemon

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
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
