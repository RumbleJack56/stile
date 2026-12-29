package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"
)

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
