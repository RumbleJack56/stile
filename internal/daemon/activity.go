package daemon

import (
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	activityFileName  = "activity.json"
	agentHeader       = "X-Stile-Agent"
	heartbeatInterval = 5 * time.Second
	callsFileName     = "calls.json"
	keptCalls         = 5
	maxActivityNote   = 500
	maxChatID         = 200
	quietAfter        = 15 * time.Minute
	StateIdle         = "idle"
	StateStopped      = "stopped"
	StateWorking      = "working"
)

type Activity struct {
	State    string    `json:"state"`
	Note     string    `json:"note,omitempty"`
	Since    time.Time `json:"since,omitzero"`
	LastSeen time.Time `json:"last_seen,omitzero"`
	Agents   []Agent   `json:"agents,omitempty"`
}

type activityRequest struct {
	State string `json:"state"`
	Note  string `json:"note"`
	Agent Agent  `json:"agent,omitzero"`
}

func (a Activity) OthersWorking(agent Agent) []Agent {
	if a.State != StateWorking {
		return nil
	}
	return agent.others(a.Agents)
}

func (a Activity) LeftByAnother(agent Agent) bool {
	return a.State == StateStopped && len(agent.others(a.Agents)) > 0
}

func (a Activity) agentSummary() string {
	return fmt.Sprintf("%s %d", a.State, len(a.Agents))
}

func (a Activity) current() Activity {
	current, _ := currentActivities(a)
	return current[0]
}

func currentActivities(stored ...Activity) ([]Activity, error) {
	var pids []int
	for _, activity := range stored {
		for _, agent := range activity.Agents {
			pids = append(pids, agent.PID)
		}
	}
	if len(pids) == 0 {
		return stored, nil
	}
	table, err := readProcesses(pids...)
	if err != nil {
		return stored, err
	}
	current := slices.Clone(stored)
	for index, activity := range stored {
		running := table.running(activity.Agents)
		switch {
		case len(running) == len(activity.Agents):
		case len(running) == 0:
			current[index].State = StateStopped
		default:
			current[index].Agents = running
			current[index].Note = running[len(running)-1].Note
		}
	}
	return current, nil
}

func (a Activity) joinedBy(agent Agent, note string, now time.Time) []Agent {
	agents := a.OthersWorking(agent)
	agent.Since, agent.Note = now, note
	if known := slices.IndexFunc(a.Agents, agent.is); known >= 0 && a.State == StateWorking {
		agent.Since = a.Agents[known].Since
	}
	if process, found := readProcess(agent.PID); found && process.startedWith(agent) {
		agents = append(agents, agent)
	}
	return agents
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

func (s *projectStore) writeActivity(projectID, sessionID string, activity Activity) (Activity, error) {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return Activity{}, err
	}
	if err := writeJSONFile(filepath.Join(dir, activityFileName), activity); err != nil {
		return Activity{}, err
	}
	current := activity.current()
	s.events.publish(event{Type: activityEvent, Project: projectID, Session: sessionID, Activity: &current})
	return current, nil
}

func (s *projectStore) setActivity(project Project, session Session, state, note string, agent Agent) (Activity, error) {
	if state != StateWorking && state != StateIdle {
		return Activity{}, &requestError{http.StatusBadRequest, fmt.Sprintf("invalid state %q: use %q or %q", state, StateWorking, StateIdle)}
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxActivityNote {
		return Activity{}, &requestError{http.StatusBadRequest, fmt.Sprintf("invalid note: at most %d characters", maxActivityNote)}
	}
	if utf8.RuneCountInString(agent.Chat) > maxChatID {
		return Activity{}, &requestError{http.StatusBadRequest, fmt.Sprintf("invalid agent: the chat id is at most %d characters", maxChatID)}
	}
	if state == StateIdle {
		note = ""
	}

	if left := s.readActivity(project.ID, session.ID).current(); state == StateWorking && left.LeftByAnother(agent) {
		s.pinUncommitted(project, session, left.LastSeen)
	}

	defer s.activityLocks.lock(sessionKey(project.ID, session.ID))()
	now := time.Now().UTC()
	stored := s.readActivity(project.ID, session.ID)
	previous := stored.current()
	activity := Activity{State: state, Note: note, Since: now, LastSeen: now}
	if previous.State == state && !previous.Since.IsZero() {
		activity.Since = previous.Since
	}
	if state == StateWorking {
		activity.Agents = previous.joinedBy(agent, note, now)
	} else if others := agent.others(stored.Agents); len(others) > 0 {
		activity = stored
		activity.Agents = others
		activity.Note = others[len(others)-1].Note
	}
	return s.writeActivity(project.ID, session.ID, activity)
}

func (s *projectStore) touchActivity(projectID, sessionID string) {
	defer s.activityLocks.lock(sessionKey(projectID, sessionID))()
	activity := s.readActivity(projectID, sessionID)
	if activity.State != StateWorking || time.Since(activity.LastSeen) < heartbeatInterval || activity.current().State == StateStopped {
		return
	}
	activity.LastSeen = time.Now().UTC()
	if _, err := s.writeActivity(projectID, sessionID, activity); err != nil {
		log.Printf("recording the heartbeat of session %q: %v", sessionID, err)
	}
}

func (s *projectStore) readCalls(projectID, sessionID string) (path string, calls []string, err error) {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return "", nil, err
	}
	path = filepath.Join(dir, callsFileName)
	if _, err := readJSONFile(path, &calls); err != nil {
		log.Printf("reading the calls of session %q: %v", sessionID, err)
		calls = nil
	}
	return path, calls, nil
}

func (s *projectStore) logCall(projectID, sessionID, command string) {
	if command == "status" || command == "handover" {
		return
	}
	defer s.activityLocks.lock(sessionKey(projectID, sessionID))()
	path, calls, err := s.readCalls(projectID, sessionID)
	if err == nil {
		calls = slices.Compact(append(calls, time.Now().Format(time.RFC3339)+" "+command))
		err = writeJSONFile(path, calls[max(0, len(calls)-keptCalls):])
	}
	if err != nil {
		log.Printf("logging a call in session %q: %v", sessionID, err)
	}
}

func (s *projectStore) handleActivity(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request activityRequest
	if !readJSON(w, req, &request) {
		return
	}
	activity, err := s.setActivity(project, session, request.State, request.Note, request.Agent)
	if err != nil {
		writeFailure(w, err, "record the activity")
		return
	}
	writeJSON(w, activity)
}
