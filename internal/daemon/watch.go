package daemon

import (
	"context"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"time"

	"stile/internal/gitdeps"
)

const sessionPollInterval = 2 * time.Second

type sessionPoller struct {
	viewers  int
	stop     context.CancelFunc
	baseline chan struct{}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (s *projectStore) announcing(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		handler(recorder, req)
		if recorder.status < http.StatusMultipleChoices {
			s.events.publish(event{Type: changedEvent, Project: req.PathValue("id"), Session: req.PathValue("session")})
		}
	}
}

func (s *projectStore) watchSession(projectID, sessionID string) (baseline <-chan struct{}, release func()) {
	key := sessionKey(projectID, sessionID)
	s.pollersMu.Lock()
	defer s.pollersMu.Unlock()
	if s.pollers == nil {
		s.pollers = map[string]*sessionPoller{}
	}
	poller := s.pollers[key]
	if poller == nil {
		ctx, stop := context.WithCancel(context.Background())
		poller = &sessionPoller{stop: stop, baseline: make(chan struct{})}
		s.pollers[key] = poller
		go s.pollSession(ctx, projectID, sessionID, poller.baseline)
	}
	poller.viewers++
	return poller.baseline, func() {
		s.pollersMu.Lock()
		defer s.pollersMu.Unlock()
		poller.viewers--
		if poller.viewers == 0 {
			poller.stop()
			delete(s.pollers, key)
		}
	}
}

func (s *projectStore) pollSession(ctx context.Context, projectID, sessionID string, baseline chan<- struct{}) {
	last := s.sessionFingerprint(projectID, sessionID)
	close(baseline)
	ticker := time.NewTicker(sessionPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			next := s.sessionFingerprint(projectID, sessionID)
			if next != last {
				last = next
				s.events.publish(event{Type: changedEvent, Project: projectID, Session: sessionID})
			}
		}
	}
}

func (s *projectStore) changedAgents(seen map[string]string) []event {
	files, _ := fs.Glob(os.DirFS(s.dir), "*/sessions/*/"+activityFileName)
	var sessions []event
	var stored []Activity
	for _, file := range files {
		parts := strings.Split(file, "/")
		if activity := s.readActivity(parts[0], parts[2]); len(activity.Agents) > 0 {
			sessions = append(sessions, event{Type: activityEvent, Project: parts[0], Session: parts[2]})
			stored = append(stored, activity)
		}
	}
	current, err := currentActivities(stored...)
	if err != nil {
		return nil
	}
	var changed []event
	for index, next := range sessions {
		before, found := seen[sessionKey(next.Project, next.Session)]
		if !found {
			before = stored[index].agentSummary()
		}
		if current[index].agentSummary() != before {
			next.Activity = &current[index]
			changed = append(changed, next)
		}
	}
	return changed
}

func (s *projectStore) sessionFingerprint(projectID, sessionID string) string {
	defer s.lockSession(projectID, sessionID)()
	project, err := s.get(projectID)
	if err != nil {
		return ""
	}
	session, err := s.getSession(projectID, sessionID)
	if err != nil {
		return ""
	}
	if session.Archived != nil {
		return "archived"
	}
	tip, _ := gitdeps.ResolveCommit(project.Path, session.ref())
	work, _ := gitdeps.WorktreeFingerprint(session.Worktree)
	return tip + "|" + work
}
