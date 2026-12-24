package daemon

import (
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"

	"stile/internal/gitdeps"
)

const acceptedFileName = "accepted.json"

var hunkIDPattern = regexp.MustCompile(`^[0-9a-z-]{1,80}$`)

type acceptRequest struct {
	Accepted bool                `json:"accepted"`
	Changes  map[string][]string `json:"changes"`
}

func (s *projectStore) readAccepted(projectID, sessionID string) (map[string][]string, error) {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return nil, err
	}
	accepted := map[string][]string{}
	if _, err := readJSONFile(filepath.Join(dir, acceptedFileName), &accepted); err != nil {
		return nil, err
	}
	return accepted, nil
}

func (s *projectStore) setAccepted(project Project, session Session, request acceptRequest) error {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()

	if len(request.Changes) == 0 {
		return &requestError{http.StatusBadRequest, "name at least one change"}
	}
	commits, err := gitdeps.BranchCommits(project.Path, session.BaseCommit, "refs/heads/"+session.Branch)
	if err != nil {
		return err
	}
	for commitID, ids := range request.Changes {
		if !slices.ContainsFunc(commits, func(commit gitdeps.BranchCommit) bool { return commit.ID == commitID }) {
			return &requestError{http.StatusConflict, fmt.Sprintf("commit %.7s is no longer in this session, so nothing was saved: refresh the page and try again", commitID)}
		}
		for _, id := range ids {
			if !hunkIDPattern.MatchString(id) {
				return &requestError{http.StatusBadRequest, fmt.Sprintf("%q is not a hunk id", id)}
			}
		}
	}
	accepted, err := s.readAccepted(project.ID, session.ID)
	if err != nil {
		return err
	}
	for commitID, ids := range request.Changes {
		kept := slices.DeleteFunc(accepted[commitID], func(id string) bool { return slices.Contains(ids, id) })
		if request.Accepted {
			kept = append(kept, ids...)
		}
		accepted[commitID] = kept
	}
	dir, err := s.sessionDir(project.ID, session.ID)
	if err != nil {
		return err
	}
	return writeJSONFile(filepath.Join(dir, acceptedFileName), accepted)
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
	if err := s.setAccepted(project, session, request); err != nil {
		writeFailure(w, err, "save the accepted hunks")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
