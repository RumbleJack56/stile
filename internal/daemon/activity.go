package daemon

import (
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	activityFileName  = "activity.json"
	agentHeader       = "X-Stile-Agent"
	heartbeatInterval = 5 * time.Second
	maxActivityNote   = 200
	StateIdle         = "idle"
	StateWorking      = "working"
)

type Activity struct {
	State    string    `json:"state"`
	Note     string    `json:"note,omitempty"`
	Since    time.Time `json:"since,omitzero"`
	LastSeen time.Time `json:"last_seen,omitzero"`
}

func (s *projectStore) readActivity(projectID, sessionID string) Activity {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return Activity{State: StateIdle}
	}
	var activity Activity
	found, err := readJSONFile(filepath.Join(dir, activityFileName), &activity)
	if err != nil {
		log.Printf("reading the activity of session %q: %v", sessionID, err)
	}
	if !found || err != nil || (activity.State != StateWorking && activity.State != StateIdle) {
		return Activity{State: StateIdle}
	}
	return activity
}

func (s *projectStore) writeActivity(projectID, sessionID string, activity Activity) error {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return err
	}
	if err := writeJSONFile(filepath.Join(dir, activityFileName), activity); err != nil {
		return err
	}
	s.events.publish(event{Type: activityEvent, Project: projectID, Session: sessionID, Activity: &activity})
	return nil
}

func (s *projectStore) setActivity(project Project, session Session, state, note string) (Activity, error) {
	if state != StateWorking && state != StateIdle {
		return Activity{}, &requestError{http.StatusBadRequest, fmt.Sprintf("invalid state %q: use %q or %q", state, StateWorking, StateIdle)}
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxActivityNote {
		return Activity{}, &requestError{http.StatusBadRequest, fmt.Sprintf("invalid note: at most %d characters", maxActivityNote)}
	}
	if state == StateIdle {
		note = ""
	}

	defer s.activityLocks.lock(sessionKey(project.ID, session.ID))()
	now := time.Now().UTC()
	activity := Activity{State: state, Note: note, Since: now, LastSeen: now}
	if previous := s.readActivity(project.ID, session.ID); previous.State == state && !previous.Since.IsZero() {
		activity.Since = previous.Since
	}
	if err := s.writeActivity(project.ID, session.ID, activity); err != nil {
		return Activity{}, err
	}
	return activity, nil
}

func (s *projectStore) touchActivity(projectID, sessionID string) {
	defer s.activityLocks.lock(sessionKey(projectID, sessionID))()
	activity := s.readActivity(projectID, sessionID)
	if activity.State != StateWorking || time.Since(activity.LastSeen) < heartbeatInterval {
		return
	}
	activity.LastSeen = time.Now().UTC()
	if err := s.writeActivity(projectID, sessionID, activity); err != nil {
		log.Printf("recording the heartbeat of session %q: %v", sessionID, err)
	}
}

func (s *projectStore) handleActivity(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request struct {
		State string `json:"state"`
		Note  string `json:"note"`
	}
	if !readJSON(w, req, &request) {
		return
	}
	activity, err := s.setActivity(project, session, request.State, request.Note)
	if err != nil {
		writeFailure(w, err, "record the activity")
		return
	}
	writeJSON(w, activity)
}
