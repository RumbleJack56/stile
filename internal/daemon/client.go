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
	"strings"
	"syscall"
	"time"
)

const (
	startTimeout   = 3 * time.Second
	pollInterval   = 50 * time.Millisecond
	requestTimeout = time.Second
)

var (
	ErrNotRunning      = errors.New("daemon is not running")
	ErrProjectNotFound = errors.New("project is not registered with the daemon")
)

func Find() (Info, error) {
	s, err := newState()
	if err != nil {
		return Info{}, err
	}
	if !s.running() {
		return Info{}, ErrNotRunning
	}
	return s.info, nil
}

func EnsureRunning() (info Info, started bool, err error) {
	s, err := newState()
	if err != nil {
		return Info{}, false, err
	}
	if s.running() {
		return s.info, false, nil
	}
	if err := s.spawn(); err != nil {
		return Info{}, false, err
	}

	deadline := time.Now().Add(startTimeout)
	for time.Now().Before(deadline) {
		if s.running() {
			return s.info, true, nil
		}
		time.Sleep(pollInterval)
	}
	return Info{}, false, fmt.Errorf("daemon did not start within %s (see %s)", startTimeout, s.logPath)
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
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxRegisterBody)).Decode(&project); err != nil {
		return Project{}, err
	}
	return project, nil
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
	return resp.StatusCode == http.StatusOK && string(body) == healthBody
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
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
