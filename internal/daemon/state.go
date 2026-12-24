package daemon

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

const host = "127.0.0.1"

type Info struct {
	PID  int `json:"pid"`
	Port int `json:"port"`
}

func (i Info) Addr() string {
	return fmt.Sprintf("%s:%d", host, i.Port)
}

type state struct {
	dir      string
	infoPath string
	lockPath string
	logPath  string
	info     Info
	version  string
}

func stileDir(envName, homeRelative string) (string, error) {
	base := os.Getenv(envName)
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, filepath.FromSlash(homeRelative))
	}
	return filepath.Join(base, "stile"), nil
}

func projectsDir() (string, error) {
	dir, err := stileDir("XDG_DATA_HOME", ".local/share")
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "projects"), nil
}

func newState() (*state, error) {
	dir, err := stileDir("XDG_STATE_HOME", ".local/state")
	if err != nil {
		return nil, err
	}

	return &state{
		dir:      dir,
		infoPath: filepath.Join(dir, "daemon.json"),
		lockPath: filepath.Join(dir, "daemon.lock"),
		logPath:  filepath.Join(dir, "daemon.log"),
	}, nil
}

func (s *state) read() error {
	data, err := os.ReadFile(s.infoPath)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, &s.info)
}

func (s *state) write() error {
	return writeJSONFile(s.infoPath, s.info)
}

func (s *state) remove() {
	os.Remove(s.infoPath)
}

func (s *state) lock() (*os.File, error) {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(s.lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, fmt.Errorf("locking %s: %w", s.lockPath, err)
	}
	return file, nil
}
