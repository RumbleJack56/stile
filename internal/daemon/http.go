package daemon

import (
	"encoding/json"
	"errors"
	"log"
	"mime"
	"net/http"
	"net/url"

	"stile/internal/gitdeps"
)

const maxJSONBody = 64 << 10

type requestError struct {
	status  int
	message string
}

func (e *requestError) Error() string {
	return e.message
}

func refuseOtherSites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		hostname := (&url.URL{Host: req.Host}).Hostname()
		if hostname != host && hostname != "localhost" {
			http.Error(w, "Stile only answers at 127.0.0.1 or localhost: use one of them in the address", http.StatusForbidden)
			return
		}
		site := req.Header.Get("Sec-Fetch-Site")
		opensPage := req.Header.Get("Sec-Fetch-Dest") == "document"
		if (site == "cross-site" || site == "same-site") && !opensPage {
			http.Error(w, "Stile does not work inside another site: open it in its own tab", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, req)
	})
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
	if !ok {
		return Project{}, Session{}, false
	}
	branches, _ := gitdeps.Branches(project.Path)
	if err := s.inspect(project, session, branches).Refusal(); err != nil {
		writeFailure(w, err, "use the session")
		return Project{}, Session{}, false
	}
	return project, session, true
}
