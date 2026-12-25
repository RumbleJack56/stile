package daemon

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	eventBuffer       = 32
	keepAliveInterval = 25 * time.Second
	slowBaseline      = time.Second
	activityEvent     = "activity"
	changedEvent      = "changed"
)

type event struct {
	Type     string    `json:"type"`
	Project  string    `json:"project"`
	Session  string    `json:"session"`
	Activity *Activity `json:"activity,omitempty"`
}

type subscriber struct {
	channel chan event
	watch   string
}

type eventHub struct {
	mu          sync.Mutex
	nextID      int
	subscribers map[int]subscriber
}

func newEventHub() *eventHub {
	return &eventHub{subscribers: map[int]subscriber{}}
}

func sessionKey(projectID, sessionID string) string {
	return projectID + "/" + sessionID
}

func (h *eventHub) subscribe(watch string) (<-chan event, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	id := h.nextID
	h.nextID++
	channel := make(chan event, eventBuffer)
	h.subscribers[id] = subscriber{channel: channel, watch: watch}
	return channel, func() { h.drop(id) }
}

func (h *eventHub) drop(id int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if next, ok := h.subscribers[id]; ok {
		delete(h.subscribers, id)
		close(next.channel)
	}
}

func (h *eventHub) publish(e event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, next := range h.subscribers {
		if e.Type == changedEvent && next.watch != sessionKey(e.Project, e.Session) {
			continue
		}
		select {
		case next.channel <- e:
		default:
			delete(h.subscribers, id)
			close(next.channel)
		}
	}
}

func (s *projectStore) handleEvents(w http.ResponseWriter, req *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "this connection cannot stream", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	watch := ""
	var baseline <-chan struct{}
	if project, session, found := strings.Cut(req.URL.Query().Get("watch"), "/"); found && projectIDPattern.MatchString(project) && sessionIDPattern.MatchString(session) {
		watch = sessionKey(project, session)
		var release func()
		baseline, release = s.watchSession(project, session)
		defer release()
	}
	events, cancel := s.events.subscribe(watch)
	defer cancel()
	defer s.watchHeads()()
	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
	keepAlive := time.NewTicker(keepAliveInterval)
	defer keepAlive.Stop()
	agentCheck := time.NewTicker(sessionPollInterval)
	defer agentCheck.Stop()

	seenAgents := map[string]string{}
	send := func(next event) {
		if next.Activity != nil {
			seenAgents[sessionKey(next.Project, next.Session)] = next.Activity.agentSummary()
		}
		data, err := json.Marshal(next)
		if err != nil {
			return
		}
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", next.Type, data)
		flusher.Flush()
	}
	if baseline != nil {
		asked := time.Now()
		select {
		case <-baseline:
		case <-req.Context().Done():
			return
		case <-s.serving.Done():
			return
		}
		if time.Since(asked) > slowBaseline {
			send(event{Type: changedEvent})
		}
	}
	for {
		select {
		case <-req.Context().Done():
			return
		case <-s.serving.Done():
			return
		case next, open := <-events:
			if !open {
				return
			}
			send(next)
		case <-agentCheck.C:
			for _, next := range s.changedAgents(seenAgents) {
				send(next)
			}
		case <-keepAlive.C:
			fmt.Fprint(w, ": keep-alive\n\n")
			flusher.Flush()
		}
	}
}
