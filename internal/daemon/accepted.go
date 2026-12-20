package daemon

import (
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
)

const acceptedFileName = "accepted.json"

var hunkIDPattern = regexp.MustCompile(`^[0-9a-z-]{1,80}$`)

type acceptRequest struct {
	Hunks    []string `json:"hunks"`
	Accepted bool     `json:"accepted"`
}

type acceptedList struct {
	Accepted []string `json:"accepted"`
}

// readAccepted returns the ids of the hunks the human accepted. A reworked hunk gets a new id, so it drops out by itself.
func (s *projectStore) readAccepted(projectID, sessionID string) (map[string]bool, error) {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return nil, err
	}
	accepted := map[string]bool{}
	if _, err := readJSONFile(filepath.Join(dir, acceptedFileName), &accepted); err != nil {
		return nil, err
	}
	return accepted, nil
}

func (s *projectStore) setAccepted(project Project, session Session, request acceptRequest) (acceptedList, error) {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()

	if len(request.Hunks) == 0 {
		return acceptedList{}, &requestError{http.StatusBadRequest, "name at least one hunk"}
	}
	for _, id := range request.Hunks {
		if !hunkIDPattern.MatchString(id) {
			return acceptedList{}, &requestError{http.StatusBadRequest, fmt.Sprintf("%q is not a hunk id", id)}
		}
	}
	accepted, err := s.readAccepted(project.ID, session.ID)
	if err != nil {
		return acceptedList{}, err
	}
	for _, id := range request.Hunks {
		if request.Accepted {
			accepted[id] = true
		} else {
			delete(accepted, id)
		}
	}
	dir, err := s.sessionDir(project.ID, session.ID)
	if err != nil {
		return acceptedList{}, err
	}
	if err := writeJSONFile(filepath.Join(dir, acceptedFileName), accepted); err != nil {
		return acceptedList{}, err
	}
	list := acceptedList{Accepted: make([]string, 0, len(accepted))}
	for id := range accepted {
		list.Accepted = append(list.Accepted, id)
	}
	slices.Sort(list.Accepted)
	return list, nil
}

func (s *projectStore) handleAccepted(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request acceptRequest
	if !readJSON(w, req, &request) {
		return
	}
	list, err := s.setAccepted(project, session, request)
	if err != nil {
		writeFailure(w, err, "save the accepted hunks")
		return
	}
	writeJSON(w, list)
}
