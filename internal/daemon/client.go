package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"stile/internal/gitdeps"
)

const (
	startTimeout    = 3 * time.Second
	stopTimeout     = shutdownTimeout + 10*time.Second
	pollInterval    = 50 * time.Millisecond
	requestTimeout  = time.Second
	replaceAttempts = 10
	replyTimeout    = gitdeps.SlowLimit + 30*time.Second
)

var (
	ErrProjectNotFound = errors.New("project is not registered with the daemon")
	ErrDifferentBuild  = errors.New("the stile daemon was started by a different build of stile than this one: ask the human to run `stile open` with this same stile, which restarts the daemon")
)

var sharedGitVariables = []string{"GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_SSH", "GIT_SSH_COMMAND", "GIT_AUTHOR_NAME", "GIT_AUTHOR_EMAIL", "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL"}

func FindOrStart() (Info, error) {
	s, err := newState()
	if err != nil {
		return Info{}, err
	}
	if !s.running() {
		if _, err := s.startUnless(s.running, startTimeout); err != nil {
			return Info{}, err
		}
	}
	if s.version != Version() {
		return Info{}, ErrDifferentBuild
	}
	return s.info, nil
}

func EnsureRunning() (info Info, started bool, err error) {
	s, err := newState()
	if err != nil {
		return Info{}, false, err
	}
	for range replaceAttempts {
		if s.current() {
			return s.info, started, nil
		}
		replaced := 0
		if s.running() {
			replaced = s.info.PID
			if err := s.stop(); err != nil {
				return Info{}, false, err
			}
			fmt.Fprintln(os.Stderr, "waiting for the old stile daemon to finish its work")
		}
		if started, err = s.startUnless(func() bool { return s.running() && s.info.PID != replaced }, stopTimeout); err != nil {
			return Info{}, false, err
		}
	}
	if !s.current() {
		return Info{}, false, errors.New("another build of stile keeps starting its own daemon: stop the agents that use it, then run the command again")
	}
	return s.info, started, nil
}

func waitUntil(limit time.Duration, done func() bool) bool {
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(pollInterval) {
		if done() {
			return true
		}
	}
	return false
}

func (i Info) Register(project Project) error {
	body, err := json.Marshal(project)
	if err != nil {
		return err
	}

	client := http.Client{Timeout: requestTimeout}
	resp, err := client.Post("http://"+i.Addr()+"/api/projects", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		reason, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("daemon rejected the project: %s: %s", resp.Status, strings.TrimSpace(string(reason)))
	}
	return nil
}

func (i Info) Project(id string) (Project, error) {
	client := http.Client{Timeout: requestTimeout}
	resp, err := client.Get("http://" + i.Addr() + "/api/projects/" + url.PathEscape(id))
	if err != nil {
		return Project{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return Project{}, ErrProjectNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return Project{}, fmt.Errorf("daemon answered %s", resp.Status)
	}

	var project Project
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxJSONBody)).Decode(&project); err != nil {
		return Project{}, err
	}
	return project, nil
}

func (i Info) Sessions(projectID string) ([]SessionListItem, error) {
	var sessions []SessionListItem
	err := i.call(http.MethodGet, "/api/projects/"+url.PathEscape(projectID)+"/sessions", nil, &sessions, false)
	return sessions, err
}

func (i Info) sessionCall(method, projectID, sessionID, endpoint string, request, response any) error {
	return i.call(method, "/api/projects/"+url.PathEscape(projectID)+"/sessions/"+url.PathEscape(sessionID)+endpoint, request, response, true)
}

func calledCommand() string {
	words := os.Args[1:2]
	if slices.Contains([]string{"work", "review", "base", "sync"}, words[0]) && len(os.Args) > 2 && !strings.HasPrefix(os.Args[2], "-") {
		words = os.Args[1:3]
	}
	return strings.Join(words, " ")
}

func (i Info) call(method, path string, request, response any, agent bool) error {
	var body io.Reader
	if request != nil {
		data, err := json.Marshal(request)
		if err != nil {
			return err
		}
		if len(data) > maxJSONBody {
			return errTooLarge
		}
		body = bytes.NewReader(data)
	}
	httpRequest, err := http.NewRequest(method, "http://"+i.Addr()+path, body)
	if err != nil {
		return err
	}
	if agent {
		httpRequest.Header.Set(agentHeader, calledCommand())
	}
	if request != nil {
		httpRequest.Header.Set("Content-Type", "application/json")
	}
	client := http.Client{Timeout: replyTimeout}
	resp, err := client.Do(httpRequest)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	reply, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return json.Unmarshal(reply, response)
	case http.StatusBadRequest, http.StatusNotFound, http.StatusConflict, http.StatusInternalServerError:
		return errors.New(strings.TrimSpace(string(reply)))
	default:
		return fmt.Errorf("daemon answered %s", resp.Status)
	}
}

func (i Info) SetBase(projectID, sessionID, ref string) (Session, error) {
	var session Session
	err := i.sessionCall(http.MethodPost, projectID, sessionID, "/base", map[string]string{"ref": ref}, &session)
	return session, err
}

func (i Info) Hunks(projectID, sessionID, ref string) (HunkReport, error) {
	endpoint := "/hunks"
	if ref != "" {
		endpoint += "?commit=" + url.QueryEscape(ref)
	}
	var report HunkReport
	err := i.sessionCall(http.MethodGet, projectID, sessionID, endpoint, nil, &report)
	return report, err
}

func (i Info) Handover(projectID, sessionID string) (Handover, error) {
	var handover Handover
	err := i.sessionCall(http.MethodGet, projectID, sessionID, "/handover", nil, &handover)
	return handover, err
}

func (i Info) Siblings(projectID, sessionID string) ([]Sibling, error) {
	var siblings []Sibling
	err := i.sessionCall(http.MethodGet, projectID, sessionID, "/siblings", nil, &siblings)
	return siblings, err
}

func (i Info) Standing(projectID, sessionID string) (*Sync, error) {
	var found *Sync
	err := i.sessionCall(http.MethodGet, projectID, sessionID, "/standing", nil, &found)
	return found, err
}

func (i Info) Annotate(projectID, sessionID, ref string, annotations []AnnotationInput) (HunkReport, error) {
	var report HunkReport
	err := i.sessionCall(http.MethodPost, projectID, sessionID, "/annotations", annotateRequest{Commit: ref, Annotations: annotations}, &report)
	return report, err
}

func (i Info) SetBrief(projectID, sessionID, brief string) (Session, error) {
	var session Session
	err := i.sessionCall(http.MethodPost, projectID, sessionID, "/brief", map[string]string{"brief": brief}, &session)
	return session, err
}

func (i Info) SetActivity(projectID, sessionID, state, note string, agent Agent) (Activity, error) {
	var activity Activity
	err := i.sessionCall(http.MethodPost, projectID, sessionID, "/activity", activityRequest{State: state, Note: note, Agent: agent}, &activity)
	return activity, err
}

func (i Info) SyncContinue(projectID, sessionID string) (Sync, error) {
	var found Sync
	err := i.sessionCall(http.MethodPost, projectID, sessionID, "/sync/continue", struct{}{}, &found)
	return found, err
}

func (i Info) SyncDone(projectID, sessionID, summary string) (TestReport, error) {
	var report TestReport
	err := i.sessionCall(http.MethodPost, projectID, sessionID, "/sync/done", map[string]string{"summary": summary}, &report)
	return report, err
}

func (i Info) Reviews(projectID, sessionID string) ([]Review, error) {
	var reviews []Review
	err := i.sessionCall(http.MethodGet, projectID, sessionID, "/reviews", nil, &reviews)
	return reviews, err
}

func (i Info) ReplyToComment(projectID, sessionID, commentID, status, text, commit string) (Comment, error) {
	var comment Comment
	err := i.sessionCall(http.MethodPost, projectID, sessionID, "/comments/"+url.PathEscape(commentID)+"/reply", map[string]string{"status": status, "text": text, "commit": commit}, &comment)
	return comment, err
}

func (i Info) CloseReview(projectID, sessionID string, number int, summary string) (Review, error) {
	var review Review
	err := i.sessionCall(http.MethodPost, projectID, sessionID, "/reviews/"+strconv.Itoa(number)+"/done", map[string]string{"summary": summary}, &review)
	return review, err
}

func (i Info) HomeURL() string {
	return "http://" + i.Addr() + "/"
}

func (i Info) ProjectURL(id string) string {
	return "http://" + i.Addr() + "/p/" + url.PathEscape(id)
}

func (s *state) running() bool {
	if err := s.read(); err != nil {
		return false
	}

	client := http.Client{Timeout: requestTimeout}
	resp, err := client.Get("http://" + s.info.Addr() + "/health")
	if err != nil {
		return false
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, int64(len(healthBody))+1))
	if resp.StatusCode != http.StatusOK || string(body) != healthBody {
		return false
	}
	s.version = resp.Header.Get(versionHeader)
	return true
}

func (s *state) stop() error {
	pid := s.info.PID
	if pid <= 1 {
		return fmt.Errorf("daemon.json has no usable pid (%d): stop the old daemon yourself, then run the command again", pid)
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil && !errors.Is(err, syscall.ESRCH) {
		return fmt.Errorf("stopping the old daemon (pid %d): %w", pid, err)
	}
	return nil
}

func (s *state) current() bool {
	return s.running() && s.version == Version()
}

func (s *state) gone() bool {
	if s.running() {
		return false
	}
	lock, err := s.lock()
	if err == nil {
		lock.Close()
	}
	return !errors.Is(err, syscall.EWOULDBLOCK)
}

func (s *state) startUnless(ready func() bool, limit time.Duration) (started bool, err error) {
	if !waitUntil(limit, func() bool { return s.gone() || ready() }) {
		return false, errors.New("the old stile daemon is still finishing its work: run the command again in a minute")
	}
	if ready() {
		return false, nil
	}
	if err := s.spawn(); err != nil {
		return false, err
	}
	if !waitUntil(startTimeout, s.running) {
		return false, fmt.Errorf("daemon did not start within %s (see %s)", startTimeout, s.logPath)
	}
	return true, nil
}

func belongsToCaller(variable string) bool {
	name, _, _ := strings.Cut(variable, "=")
	return name == "TMPDIR" || strings.HasPrefix(name, "GIT_") && !slices.Contains(sharedGitVariables, name)
}

func (s *state) spawn() error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	logFile, err := os.OpenFile(s.logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer logFile.Close()

	cmd := exec.Command(executable, "serve")
	cmd.Dir = s.dir
	cmd.Env = slices.DeleteFunc(os.Environ(), belongsToCaller)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
