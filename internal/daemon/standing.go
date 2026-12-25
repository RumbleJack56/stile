package daemon

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"stile/internal/gitdeps"
)

const (
	syncNeeded      = "needed"
	standingEvent   = "standing"
	standingDelay   = time.Second
	standingsAtOnce = 4
)

var standingSlots = make(chan struct{}, standingsAtOnce)

type Sync struct {
	State  string   `json:"state"`
	Branch string   `json:"branch"`
	Files  []string `json:"files,omitempty"`
	Commit string   `json:"commit,omitempty"`
	Steps  []string `json:"steps,omitempty"`
	Stuck  bool     `json:"stuck,omitempty"`
	Busy   bool     `json:"busy,omitempty"`
}

type standingInput struct {
	mergeInput
	applied string
}

func (s *projectStore) predictUnapplied(input mergeInput, session Session, applied applications) (map[string]mergePrediction, error) {
	state := applied.state(input.repo, session, input.tip, input.onto)
	if state.rewritten || state.from == input.tip {
		return nil, nil
	}
	if merges, err := gitdeps.HasMerges(input.repo, state.from, input.tip); err != nil || merges {
		return nil, err
	}
	input.base = state.from
	return s.predict(input)
}

type standing struct {
	once        sync.Once
	done        atomic.Bool
	predictions map[string]mergePrediction
}

func (e *standing) sync(branch string) *Sync {
	squash, replay := e.predictions[squashStrategy], e.predictions[replayStrategy]
	if !squash.Conflicted || !replay.Conflicted {
		return nil
	}
	found := &Sync{State: syncNeeded, Branch: branch}
	for _, conflict := range squash.Conflicts {
		found.Files = append(found.Files, conflict.File)
	}
	return found
}

func (s *projectStore) settleStanding(input standingInput, entry *standing, session Session, applied applications) {
	entry.once.Do(func() {
		predictions, err := s.predictUnapplied(input.mergeInput, session, applied)
		if err != nil {
			s.standings.Delete(input)
			log.Printf("checking for conflicts in %s: %v", input.repo, err)
		}
		entry.predictions = predictions
		entry.done.Store(true)
	})
}

func (s *projectStore) standingOf(project Project, session Session, damage Damage, refs map[string]string, wait bool) (*Sync, map[string]mergePrediction) {
	branch := strings.TrimPrefix(refs["HEAD"], "refs/heads/")
	input := standingInput{mergeInput: mergeInput{repo: project.Path, base: session.BaseCommit, onto: refs[refs["HEAD"]], tip: refs[session.ref()]}}
	if session.Archived != nil || damage.Damaged != "" || input.onto == "" || input.tip == "" || input.tip == input.base || !gitdeps.RunsGit240() {
		return s.answer(project.ID, session.ID, nil), nil
	}
	applied, err := s.settleApplied(project, session.ID)
	if err != nil {
		log.Printf("checking session %q for conflicts: %v", session.ID, err)
		return s.answer(project.ID, session.ID, nil), nil
	}
	for _, application := range applied {
		input.applied += fmt.Sprintln(application.Tip, application.Base, application.Commits, refs["refs/heads/"+application.Branch])
	}

	stored, loaded := s.standings.LoadOrStore(input, &standing{})
	entry := stored.(*standing)
	if wait {
		s.settleStanding(input, entry, session, applied)
	}
	if entry.done.Load() {
		return s.answer(project.ID, session.ID, entry.sync(branch)), entry.predictions
	}
	if !loaded {
		go func() {
			standingSlots <- struct{}{}
			s.settleStanding(input, entry, session, applied)
			<-standingSlots
			s.answer(project.ID, session.ID, entry.sync(branch))
		}()
	}
	last, _ := s.answered.Load(sessionKey(project.ID, session.ID))
	found, _ := last.(*Sync)
	return found, nil
}

func (s *projectStore) announceStanding(projectID string) {
	s.events.publish(event{Type: standingEvent, Project: projectID})
}

func (s *projectStore) syncOf(project Project, session Session, needed *Sync, refs map[string]string) *Sync {
	if session.Archived != nil {
		return nil
	}
	if run := s.waiting(project, session); run != nil {
		return s.syncingNow(project, session, run)
	}
	if needed != nil {
		return needed
	}
	found := s.untested(project.ID, session.ID)
	if found == nil || !s.hasUnapplied(project, session, refs) {
		return nil
	}
	return found
}

func (s *projectStore) hasUnapplied(project Project, session Session, refs map[string]string) bool {
	tip := refs[session.ref()]
	if tip == session.BaseCommit {
		return false
	}
	applied, err := s.settleApplied(project, session.ID)
	if err != nil {
		log.Printf("reading what session %q applied: %v", session.ID, err)
		return true
	}
	return tip == "" || applied.state(project.Path, session, tip, cmp.Or(refs[refs["HEAD"]], "HEAD")).from != tip
}

func (s *projectStore) answer(projectID, sessionID string, found *Sync) *Sync {
	before, _ := s.answered.Swap(sessionKey(projectID, sessionID), found)
	if last, _ := before.(*Sync); !reflect.DeepEqual(last, found) {
		if _, due := s.announcements.LoadOrStore(projectID, true); !due {
			time.AfterFunc(standingDelay, func() {
				s.announcements.Delete(projectID)
				s.announceStanding(projectID)
			})
		}
	}
	return found
}

func (s *projectStore) handleStanding(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	refs := refsOf(project)
	needed, _ := s.standingOf(project, session, s.inspect(project, session, refs), refs, true)
	writeJSON(w, s.syncOf(project, session, needed, refs))
}

func refsOf(project Project) map[string]string {
	refs, err := gitdeps.SessionRefs(project.Path)
	if err != nil {
		log.Printf("reading the branches of %s: %v", project.Path, err)
	}
	return refs
}

type headSeen struct {
	files string
	at    string
}

func (s *projectStore) watchHeads() (release func()) {
	s.pollersMu.Lock()
	defer s.pollersMu.Unlock()
	if s.pageStreams == 0 {
		ctx, stop := context.WithCancel(context.Background())
		s.stopHeads = stop
		go s.pollHeads(ctx)
	}
	s.pageStreams++
	return func() {
		s.pollersMu.Lock()
		defer s.pollersMu.Unlock()
		s.pageStreams--
		if s.pageStreams == 0 {
			s.stopHeads()
		}
	}
}

func (s *projectStore) pollHeads(ctx context.Context) {
	ticker := time.NewTicker(sessionPollInterval)
	defer ticker.Stop()
	for {
		s.checkHeads()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *projectStore) checkHeads() {
	folders, _ := os.ReadDir(s.dir)
	for _, folder := range folders {
		project, err := s.get(folder.Name())
		if err != nil {
			continue
		}
		files := gitdeps.HeadFingerprint(project.Path)
		before, seen := s.heads.Load(project.ID)
		last, _ := before.(headSeen)
		if seen && last.files == files {
			continue
		}
		refs := refsOf(project)
		at := refs["HEAD"] + " " + refs[refs["HEAD"]]
		s.heads.Store(project.ID, headSeen{files, at})
		if seen && last.at != at {
			s.events.publish(event{Type: standingEvent, Project: project.ID})
		}
	}
}
