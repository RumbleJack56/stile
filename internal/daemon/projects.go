package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

const (
	maxJSONBody     = 64 << 10
	projectFileName = "project.json"
)

var (
	projectIDPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	errInvalidProjectID = errors.New("project id must be letters, digits, '.', '_' or '-', at most 64 characters, starting with a letter or digit")
)

type Project struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

type projectStore struct {
	mu        sync.Mutex
	sessionMu sync.Mutex
	dir       string
}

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
	data, err := json.MarshalIndent(project, "", "  ")
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, projectFileName), data, 0o600)
}

func (s *projectStore) get(id string) (Project, error) {
	dir, err := s.projectDir(id)
	if err != nil {
		return Project{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(filepath.Join(dir, projectFileName))
	if err != nil {
		return Project{}, err
	}
	var project Project
	if err := json.Unmarshal(data, &project); err != nil {
		return Project{}, fmt.Errorf("%s of project %q is corrupt: %w", projectFileName, id, err)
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

func readJSON(w http.ResponseWriter, req *http.Request, into any) bool {
	if mediaType, _, _ := mime.ParseMediaType(req.Header.Get("Content-Type")); mediaType != "application/json" {
		http.Error(w, "content type must be application/json", http.StatusUnsupportedMediaType)
		return false
	}
	body := http.MaxBytesReader(w, req.Body, maxJSONBody)
	if err := json.NewDecoder(body).Decode(into); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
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
