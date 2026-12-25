package daemon

import (
	"context"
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
	"sync"
	"time"
)

const (
	projectFileName = "project.json"
)

var (
	projectIDPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	errInvalidProjectID = errors.New("project id must be letters, digits, '.', '_' or '-', at most 64 characters, starting with a letter or digit")
)

type Project struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	OpenedAt time.Time `json:"opened_at,omitzero"`
}

type projectStore struct {
	serving       context.Context
	mu            sync.Mutex
	sessionLocks  keyedLock
	activityLocks keyedLock
	applyLocks    keyedLock
	dir           string
	events        *eventHub
	pollersMu     sync.Mutex
	pollers       map[string]*sessionPoller
	predictions   sync.Map
	hunks         *hunkCache
}

type projectSummary struct {
	Project
	Sessions   int               `json:"sessions"`
	Archived   int               `json:"archived"`
	Working    int               `json:"working"`
	LastActive time.Time         `json:"last_active"`
	Missing    bool              `json:"missing"`
	Recent     []SessionListItem `json:"recent"`
}

const recentSessionsShown = 3

func (s *projectStore) projectDir(id string) (string, error) {
	if !projectIDPattern.MatchString(id) {
		return "", fmt.Errorf("%w, got %q", errInvalidProjectID, id)
	}
	return filepath.Join(s.dir, id), nil
}

func (s *projectStore) save(project Project) error {
	dir, err := s.projectDir(project.ID)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSONFile(filepath.Join(dir, projectFileName), project)
}

func (s *projectStore) get(id string) (Project, error) {
	dir, err := s.projectDir(id)
	if err != nil {
		return Project{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(dir, projectFileName)
	var project Project
	found, err := readJSONFile(path, &project)
	if err != nil {
		return Project{}, err
	}
	if !found {
		return Project{}, fmt.Errorf("%s: %w", path, fs.ErrNotExist)
	}
	return project, nil
}

func (s *projectStore) projectFor(w http.ResponseWriter, req *http.Request) (Project, bool) {
	id := req.PathValue("id")
	project, err := s.get(id)
	switch {
	case err == nil:
		return project, true
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, errInvalidProjectID):
		http.NotFound(w, req)
	default:
		log.Printf("reading project %q: %v", id, err)
		http.Error(w, "cannot read project", http.StatusInternalServerError)
	}
	return Project{}, false
}

func (s *projectStore) handleRegister(w http.ResponseWriter, req *http.Request) {
	var project Project
	if !readJSON(w, req, &project) {
		return
	}
	if project.Name == "" {
		http.Error(w, "invalid project: name is required", http.StatusBadRequest)
		return
	}

	project.OpenedAt = time.Now().UTC()
	if err := s.save(project); errors.Is(err, errInvalidProjectID) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	} else if err != nil {
		log.Printf("saving project %q: %v", project.ID, err)
		http.Error(w, "cannot save project", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *projectStore) handleProject(w http.ResponseWriter, req *http.Request) {
	project, ok := s.projectFor(w, req)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(project)
}

func (s *projectStore) summarize(project Project) projectSummary {
	summary := projectSummary{Project: project, LastActive: project.OpenedAt}
	if summary.LastActive.IsZero() {
		if info, err := os.Stat(filepath.Join(s.dir, project.ID, projectFileName)); err == nil {
			summary.LastActive = info.ModTime().UTC()
		}
	}
	if _, err := os.Stat(project.Path); err != nil {
		summary.Missing = true
	}

	sessions, err := s.listSessions(project.ID)
	if err != nil {
		log.Printf("listing the sessions of project %q: %v", project.ID, err)
	}
	items := s.listItems(project, sessions)
	for _, item := range items {
		if item.Activity.State == StateWorking && time.Since(item.Activity.LastSeen) < quietAfter {
			summary.Working += max(1, len(item.Activity.Agents))
		}
		if item.LastActive.After(summary.LastActive) {
			summary.LastActive = item.LastActive
		}
	}
	items = slices.DeleteFunc(items, func(item SessionListItem) bool { return item.Archived != nil })
	summary.Sessions, summary.Archived = len(items), len(sessions)-len(items)
	slices.SortStableFunc(items, func(a, b SessionListItem) int {
		return b.LastActive.Compare(a.LastActive)
	})
	shown := min(len(items), recentSessionsShown)
	damaged := slices.DeleteFunc(slices.Clone(items[shown:]), func(item SessionListItem) bool { return item.Damaged == "" })
	summary.Recent = append(items[:shown], damaged...)
	return summary
}

func (s *projectStore) listProjects() ([]projectSummary, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return []projectSummary{}, nil
	}
	if err != nil {
		return nil, err
	}

	summaries := []projectSummary{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		project, err := s.get(entry.Name())
		if err != nil {
			log.Printf("skipping project %q: %v", entry.Name(), err)
			continue
		}
		summaries = append(summaries, s.summarize(project))
	}
	slices.SortFunc(summaries, func(a, b projectSummary) int {
		if byRecency := b.LastActive.Compare(a.LastActive); byRecency != 0 {
			return byRecency
		}
		return strings.Compare(a.Name, b.Name)
	})
	return summaries, nil
}

func (s *projectStore) handleListProjects(w http.ResponseWriter, req *http.Request) {
	summaries, err := s.listProjects()
	if err != nil {
		log.Printf("listing projects: %v", err)
		http.Error(w, "cannot list the projects", http.StatusInternalServerError)
		return
	}
	writeJSON(w, summaries)
}
