package daemon

import (
	"context"
	"net/http"
	"time"

	"stile/internal/gitdeps"
)

const sessionPollInterval = 2 * time.Second

type sessionPoller struct {
	viewers int
	stop    context.CancelFunc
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

func (s *projectStore) watchSession(projectID, sessionID string) func() {
	key := sessionKey(projectID, sessionID)
	s.pollersMu.Lock()
	defer s.pollersMu.Unlock()
	if s.pollers == nil {
		s.pollers = map[string]*sessionPoller{}
	}
	poller := s.pollers[key]
	if poller == nil {
		ctx, stop := context.WithCancel(context.Background())
		poller = &sessionPoller{stop: stop}
		s.pollers[key] = poller
		go s.pollSession(ctx, projectID, sessionID)
	}
	poller.viewers++
	return func() {
		s.pollersMu.Lock()
		defer s.pollersMu.Unlock()
		poller.viewers--
		if poller.viewers == 0 {
			poller.stop()
			delete(s.pollers, key)
		}
	}
}

func (s *projectStore) pollSession(ctx context.Context, projectID, sessionID string) {
	ticker := time.NewTicker(sessionPollInterval)
	defer ticker.Stop()
	last := s.sessionFingerprint(projectID, sessionID)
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

func (s *projectStore) sessionFingerprint(projectID, sessionID string) string {
	project, err := s.get(projectID)
	if err != nil {
		return ""
	}
	session, err := s.getSession(projectID, sessionID)
	if err != nil {
		return ""
	}
	tip, _ := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
	work, _ := gitdeps.WorktreeFingerprint(session.Worktree)
	return tip + "|" + work
}
