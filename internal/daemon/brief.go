package daemon

import (
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"
)

const maxBrief = 1200

func (s *projectStore) setBrief(project Project, sessionID, brief string) (Session, error) {
	brief = strings.TrimSpace(brief)
	if utf8.RuneCountInString(brief) > maxBrief {
		return Session{}, &requestError{http.StatusBadRequest, fmt.Sprintf("invalid brief: at most %d characters, got %d: keep it to what the human asked for and why", maxBrief, utf8.RuneCountInString(brief))}
	}

	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	session, err := s.getSession(project.ID, sessionID)
	if err != nil {
		return Session{}, err
	}
	session.Brief = brief
	if err := s.saveSession(project.ID, session); err != nil {
		return Session{}, err
	}
	return session, nil
}

func (s *projectStore) handleBrief(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request struct {
		Brief string `json:"brief"`
	}
	if !readJSON(w, req, &request) {
		return
	}
	updated, err := s.setBrief(project, session.ID, request.Brief)
	if err != nil {
		writeFailure(w, err, "save the brief")
		return
	}
	writeJSON(w, updated)
}
