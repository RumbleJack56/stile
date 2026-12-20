package daemon

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"
)

const (
	eventBuffer       = 32
	keepAliveInterval = 25 * time.Second
	activityEvent     = "activity"
)

type event struct {
	Type     string   `json:"type"`
	Project  string   `json:"project"`
	Session  string   `json:"session"`
	Activity Activity `json:"activity"`
}

type eventHub struct {
	mu          sync.Mutex
	nextID      int
	subscribers map[int]chan event
}

func newEventHub() *eventHub {
	return &eventHub{subscribers: map[int]chan event{}}
}

func (h *eventHub) subscribe() (<-chan event, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	id := h.nextID
	h.nextID++
	channel := make(chan event, eventBuffer)
	h.subscribers[id] = channel
	return channel, func() { h.drop(id) }
}

func (h *eventHub) drop(id int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if channel, ok := h.subscribers[id]; ok {
		delete(h.subscribers, id)
		close(channel)
	}
}

func (h *eventHub) publish(e event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, channel := range h.subscribers {
		select {
		case channel <- e:
		default:
			delete(h.subscribers, id)
			close(channel)
		}
	}
}

func (h *eventHub) closeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, channel := range h.subscribers {
		delete(h.subscribers, id)
		close(channel)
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
	events, cancel := s.events.subscribe()
	defer cancel()

	fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
	keepAlive := time.NewTicker(keepAliveInterval)
	defer keepAlive.Stop()
	for {
		select {
		case <-req.Context().Done():
			return
		case next, open := <-events:
			if !open {
				return
			}
			data, err := json.Marshal(next)
			if err != nil {
				continue
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", next.Type, data)
			flusher.Flush()
		case <-keepAlive.C:
			fmt.Fprint(w, ": keep-alive\n\n")
			flusher.Flush()
		}
	}
}
