package daemon

import "sync"

type keyedLock struct {
	locks sync.Map
}

func (k *keyedLock) lock(key string) (unlock func()) {
	entry, _ := k.locks.LoadOrStore(key, &sync.Mutex{})
	lock := entry.(*sync.Mutex)
	lock.Lock()
	return lock.Unlock
}

func (s *projectStore) lockSession(projectID, sessionID string) (unlock func()) {
	return s.sessionLocks.lock(sessionKey(projectID, sessionID))
}
