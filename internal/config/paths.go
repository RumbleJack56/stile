package config

import (
	"os"
	"path/filepath"

	"stile/internal/core"
)

// Paths holds the XDG base directories, each already suffixed with /stile.
type Paths struct{ Data, State, Config string }

// DefaultPaths resolves the XDG base directories. An absolute XDG variable wins;
// otherwise the default under $HOME is used. A relative or empty value is ignored.
func DefaultPaths() (Paths, error) {
	data, dataOK := xdgBase("XDG_DATA_HOME", ".local/share")
	state, stateOK := xdgBase("XDG_STATE_HOME", ".local/state")
	cfg, cfgOK := xdgBase("XDG_CONFIG_HOME", ".config")
	if !dataOK || !stateOK || !cfgOK {
		return Paths{}, core.E(core.ErrPrecondition, "cannot locate stile directories: $HOME is unset and an XDG directory is not absolute", "set HOME")
	}
	return Paths{
		Data:   filepath.Join(data, "stile"),
		State:  filepath.Join(state, "stile"),
		Config: filepath.Join(cfg, "stile"),
	}, nil
}

// xdgBase returns the absolute value of env, else $HOME/fallback. ok is false when
// the fallback is needed and $HOME is unset.
func xdgBase(env, fallback string) (string, bool) {
	if v := os.Getenv(env); filepath.IsAbs(v) {
		return v, true
	}
	home := os.Getenv("HOME")
	if home == "" {
		return "", false
	}
	return filepath.Join(home, fallback), true
}

// ProjectDir is Data/projects/<pid>.
func (p Paths) ProjectDir(pid core.ProjectID) string {
	return filepath.Join(p.Data, "projects", string(pid))
}

// SessionDir is ProjectDir/sessions/<sid>.
func (p Paths) SessionDir(pid core.ProjectID, sid core.SessionID) string {
	return filepath.Join(p.ProjectDir(pid), "sessions", string(sid))
}

// WorktreeDir is ProjectDir/worktrees/<sid>.
func (p Paths) WorktreeDir(pid core.ProjectID, sid core.SessionID) string {
	return filepath.Join(p.ProjectDir(pid), "worktrees", string(sid))
}

// PersonalConfig is ProjectDir/personal.toml.
func (p Paths) PersonalConfig(pid core.ProjectID) string {
	return filepath.Join(p.ProjectDir(pid), "personal.toml")
}

// SnapshotDir is ProjectDir/config/approved.
func (p Paths) SnapshotDir(pid core.ProjectID) string {
	return filepath.Join(p.ProjectDir(pid), "config", "approved")
}

// SnapshotFile is SnapshotDir/<hash>.toml.
func (p Paths) SnapshotFile(pid core.ProjectID, hash string) string {
	return filepath.Join(p.SnapshotDir(pid), hash+".toml")
}
