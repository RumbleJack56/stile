package daemon

import (
	"encoding/json"
	"errors"
	"log"
	"mime"
	"net/http"
)

const maxJSONBody = 64 << 10

type requestError struct {
	status  int
	message string
}

func (e *requestError) Error() string {
	return e.message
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

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(value)
}

func writeFailure(w http.ResponseWriter, err error, doing string) {
	var refusal *requestError
	if errors.As(err, &refusal) {
		http.Error(w, refusal.message, refusal.status)
		return
	}
	log.Printf("%s: %v", doing, err)
	http.Error(w, "cannot "+doing+": "+err.Error(), http.StatusInternalServerError)
}

func (s *projectStore) sessionRequest(w http.ResponseWriter, req *http.Request) (Project, Session, bool) {
	project, ok := s.projectFor(w, req)
	if !ok {
		return Project{}, Session{}, false
	}
	session, ok := s.sessionFor(w, req, project)
	return project, session, ok
}
