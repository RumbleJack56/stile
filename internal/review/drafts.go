package review

import (
	"sync"

	"stile/internal/core"
)

// DraftStore persists each session's unsent draft under the session directory.
type DraftStore struct {
	dir func(core.SessionID) string
	mu  sync.Mutex
}

// NewDraftStore returns a DraftStore that resolves a session's directory with sessionDir.
func NewDraftStore(sessionDir func(core.SessionID) string) *DraftStore {
	return &DraftStore{dir: sessionDir}
}
