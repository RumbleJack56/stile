package engine

import (
	"fmt"
	"sync"

	"stile/internal/core"
)

// LockTable is the per-session writer lock (I3, R2.2): an agent turn, a human direct edit,
// or Stile during a restack or apply. It lives in memory and resets on daemon restart.
// Holds are re-entrant per holder.
//
// notify is called outside the state mutex, once per free/held transition, in the order the
// transitions happened. It may call Holder and Info. It must NOT call Acquire, Hold, Unhold,
// Release or ForceRelease: those take notifyMu, which the notifying goroutine still holds.
type LockTable struct {
	notifyMu sync.Mutex // serialises every mutation with its notify call; taken before mu
	mu       sync.Mutex // guards held and gen; never held while notify runs
	held     map[core.SessionID]*lockState
	gen      uint64
	notify   func(s core.SessionID, h core.LockHolder, reason string)
}

type lockState struct {
	holder core.LockHolder
	reason string
	depth  int             // anonymous holds taken by Acquire
	keys   map[string]bool // named holds taken by Hold
	gen    uint64          // generation of this lock; a new lock gets a new generation
}

// NewLockTable returns an empty table that calls notify on every free/held transition.
// See LockTable for the rules notify must follow.
func NewLockTable(notify func(s core.SessionID, h core.LockHolder, reason string)) *LockTable {
	return &LockTable{held: map[core.SessionID]*lockState{}, notify: notify}
}

// Acquire takes one anonymous hold of s for h. The returned release drops that hold; it is
// a no-op once called twice, or after the lock was released or force-released.
func (t *LockTable) Acquire(s core.SessionID, h core.LockHolder, reason string) (func(), error) {
	t.notifyMu.Lock()
	defer t.notifyMu.Unlock()
	t.mu.Lock()
	st, created, err := t.takeLocked(s, h, reason)
	if err != nil {
		t.mu.Unlock()
		return nil, err
	}
	st.depth++
	gen := st.gen
	t.mu.Unlock()
	if created {
		t.notify(s, h, reason)
	}

	var once sync.Once
	release := func() {
		once.Do(func() {
			t.notifyMu.Lock()
			defer t.notifyMu.Unlock()
			t.mu.Lock()
			cur := t.held[s]
			if cur == nil || cur.gen != gen {
				t.mu.Unlock()
				return
			}
			cur.depth--
			freed := t.dropIfFreeLocked(s, cur)
			t.mu.Unlock()
			if freed {
				t.notify(s, "", "")
			}
		})
	}
	return release, nil
}

// Hold adds the named hold key for h on s. added is false when h already holds key.
func (t *LockTable) Hold(s core.SessionID, h core.LockHolder, key, reason string) (bool, error) {
	t.notifyMu.Lock()
	defer t.notifyMu.Unlock()
	t.mu.Lock()
	st, created, err := t.takeLocked(s, h, reason)
	if err != nil {
		t.mu.Unlock()
		return false, err
	}
	if st.keys[key] {
		t.mu.Unlock()
		return false, nil
	}
	st.keys[key] = true
	t.mu.Unlock()
	if created {
		t.notify(s, h, reason)
	}
	return true, nil
}

// Unhold drops the named hold key of h on s. Other holds, including an Acquire, stay.
func (t *LockTable) Unhold(s core.SessionID, h core.LockHolder, key string) {
	t.notifyMu.Lock()
	defer t.notifyMu.Unlock()
	t.mu.Lock()
	st := t.held[s]
	if st == nil || st.holder != h {
		t.mu.Unlock()
		return
	}
	delete(st.keys, key)
	freed := t.dropIfFreeLocked(s, st)
	t.mu.Unlock()
	if freed {
		t.notify(s, "", "")
	}
}

// Release drops every hold of h on s. It does nothing when h does not hold s.
func (t *LockTable) Release(s core.SessionID, h core.LockHolder) {
	t.notifyMu.Lock()
	defer t.notifyMu.Unlock()
	t.mu.Lock()
	st := t.held[s]
	if st == nil || st.holder != h {
		t.mu.Unlock()
		return
	}
	delete(t.held, s)
	t.mu.Unlock()
	t.notify(s, "", "")
}

// ForceRelease drops the lock of an agent or human holder (the lock/release endpoint, RS7).
// A stile holder is running a git operation and is refused with locked.
func (t *LockTable) ForceRelease(s core.SessionID) error {
	t.notifyMu.Lock()
	defer t.notifyMu.Unlock()
	t.mu.Lock()
	st := t.held[s]
	if st == nil {
		t.mu.Unlock()
		return nil
	}
	if st.holder == core.LockHolderStile {
		err := lockedErr(st)
		t.mu.Unlock()
		return err
	}
	delete(t.held, s)
	t.mu.Unlock()
	t.notify(s, "", "")
	return nil
}

// Holder returns the holder of s, or "" when free.
func (t *LockTable) Holder(s core.SessionID) core.LockHolder {
	h, _ := t.Info(s)
	return h
}

// Info returns the holder and reason of s, or "", "" when free.
func (t *LockTable) Info(s core.SessionID) (core.LockHolder, string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	st := t.held[s]
	if st == nil {
		return "", ""
	}
	return st.holder, st.reason
}

// takeLocked returns the lock of s for h, creating a free lock when none is held. created
// reports a free-to-held change. A re-entrant take keeps the reason of the first hold.
// The caller holds t.mu.
func (t *LockTable) takeLocked(s core.SessionID, h core.LockHolder, reason string) (*lockState, bool, error) {
	st := t.held[s]
	if st == nil {
		t.gen++
		st = &lockState{holder: h, reason: reason, keys: map[string]bool{}, gen: t.gen}
		t.held[s] = st
		return st, true, nil
	}
	if st.holder != h {
		return nil, false, lockedErr(st)
	}
	return st, false, nil
}

// dropIfFreeLocked deletes the lock of s when no hold remains and reports whether it did.
// The caller holds t.mu.
func (t *LockTable) dropIfFreeLocked(s core.SessionID, st *lockState) bool {
	if st.depth > 0 || len(st.keys) > 0 {
		return false
	}
	delete(t.held, s)
	return true
}

func lockedErr(st *lockState) error {
	var hint string
	switch st.holder {
	case core.LockHolderAgent:
		hint = "wait for the agent's turn to end, or cancel it in the UI"
	case core.LockHolderHuman:
		hint = "save or discard the edit in progress"
	default:
		hint = "a restack or apply is running; retry shortly"
	}
	return core.E(core.ErrLocked, fmt.Sprintf("session worktree is held by %s (%s)", st.holder, st.reason), hint)
}
