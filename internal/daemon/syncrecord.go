package daemon

import (
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type TestReport struct {
	Summary string    `json:"summary"`
	At      time.Time `json:"at"`
	Tip     string    `json:"tip"`
}

type keptFiles struct {
	Ref       string   `json:"ref"`
	Files     []string `json:"files"`
	Restore   string   `json:"restore"`
	Cancelled bool     `json:"cancelled,omitempty"`
}

type droppedCommit struct {
	Subject string `json:"subject"`
	Had     bool   `json:"had,omitempty"`
}

type commitPair struct {
	Old string `json:"old"`
	New string `json:"new,omitempty"`
}

type syncRun struct {
	At       time.Time           `json:"at"`
	Branch   string              `json:"branch"`
	Tip      string              `json:"tip"`
	Base     string              `json:"base"`
	Upstream string              `json:"upstream"`
	Onto     string              `json:"onto"`
	Commits  []commitPair        `json:"commits,omitempty"`
	Changed  map[string][]string `json:"changed,omitempty"`
	Dropped  []droppedCommit     `json:"dropped,omitempty"`

	Expected   bool      `json:"expected,omitempty"`
	Waiting    *syncStop `json:"waiting,omitempty"`
	Conflicted []string  `json:"conflicted,omitempty"`
	Blind      bool      `json:"blind,omitempty"`
}

type syncRecord struct {
	Current  *syncRun    `json:"current,omitempty"`
	Done     []syncRun   `json:"done,omitempty"`
	Untested *Sync       `json:"untested,omitempty"`
	Report   *TestReport `json:"report,omitempty"`
	Kept     []keptFiles `json:"kept,omitempty"`
}

func (s *projectStore) syncPath(projectID, sessionID, name string) (string, error) {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

func (s *projectStore) readSync(projectID, sessionID string) (syncRecord, error) {
	var record syncRecord
	path, err := s.syncPath(projectID, sessionID, syncFileName)
	if err != nil {
		return record, err
	}
	_, err = readJSONFile(path, &record)
	return record, err
}

func (s *projectStore) writeSync(projectID, sessionID string, record syncRecord) error {
	path, err := s.syncPath(projectID, sessionID, syncFileName)
	if err != nil {
		return err
	}
	return writeJSONFile(path, record)
}

func (s *projectStore) untested(projectID, sessionID string) *Sync {
	record, err := s.readSync(projectID, sessionID)
	if err != nil {
		return nil
	}
	return record.Untested
}

func (r syncRecord) commitNow(id string) string {
	for _, run := range r.Done {
		if at := slices.IndexFunc(run.Commits, func(pair commitPair) bool { return pair.Old == id }); at >= 0 && run.Commits[at].New != "" {
			id = run.Commits[at].New
		}
	}
	return id
}

func (r syncRecord) tipNow(id string) string {
	for _, run := range r.Done {
		if id == run.Base {
			id = run.Onto
			continue
		}
		at := slices.IndexFunc(run.Commits, func(pair commitPair) bool { return pair.Old == id })
		if at < 0 {
			continue
		}
		id = run.Onto
		for _, pair := range slices.Backward(run.Commits[:at+1]) {
			if pair.New != "" {
				id = pair.New
				break
			}
		}
	}
	return id
}

func (r syncRecord) dropped(id string) bool {
	return slices.ContainsFunc(r.Done, func(run syncRun) bool {
		return slices.ContainsFunc(run.Commits, func(pair commitPair) bool { return pair.Old == id && pair.New == "" })
	})
}

func (r syncRecord) translate(reviews []Review) {
	for reviewIndex := range reviews {
		review := &reviews[reviewIndex]
		review.Tip = r.tipNow(review.Tip)
		for index := range review.Comments {
			comment := &review.Comments[index]
			if id, found := strings.CutPrefix(comment.Context, commitContext); found {
				comment.Context = commitContext + r.commitNow(id)
			}
			if comment.Reply != nil && comment.Reply.Commit != "" {
				comment.Reply.Commit = r.commitNow(comment.Reply.Commit)
			}
		}
	}
}

func (r syncRecord) changedIn(commitID string) map[string]bool {
	if len(r.Done) == 0 {
		return nil
	}
	return idSet(r.Done[len(r.Done)-1].Changed[commitID])
}
