package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"stile/internal/core"
)

// Global is the user's global config, ConfigDir/config.toml. It holds no executable fields.
type Global struct {
	Port           int               `toml:"port"`            // 0..65535, 0 = random (default 0)
	RetentionDays  int               `toml:"retention_days"`  // 1..3650, default 180
	DefaultAdapter string            `toml:"default_adapter"` // "manual" (default) | "claude-code" (deferred to M4)
	OpenBrowser    bool              `toml:"open_browser"`    // default true
	UI             UIConfig          `toml:"ui"`
	Keys           map[string]string `toml:"keys"` // action id -> key
}

type UIConfig struct {
	Motion   string `toml:"motion"`    // auto | full | reduced | off; default auto (R9.3)
	CodeFont string `toml:"code_font"` // default "" = system monospace
}

// commandIDs are the 44 command ids of contract section 11 (keys/registry.ts).
var commandIDs = []string{
	"step.next", "step.prev", "hunk.next", "hunk.prev", "file.next", "file.prev",
	"subtask.next", "subtask.prev", "step.firstUnvisited", "thread.next", "thread.prev",
	"view.cycle", "rev.compare", "comment.add", "suggest.add", "edit.open",
	"hunk.approve", "hunk.requestChanges", "focus.tree", "focus.diff", "focus.threads",
	"focus.rules", "focus.sessions", "panels.toggle", "zen.toggle", "search.open",
	"review.submit", "draft.undo", "draft.redo", "help.toggle", "escape",
	"apply.open", "thread.resolve", "thread.reopen", "composer.save", "composer.cancel",
	"plan.add", "plan.delete", "plan.rename", "plan.moveUp", "plan.moveDown",
	"plan.deps", "plan.split", "plan.submit",
}

// reservedChords are the browser-reserved chords of spec 4.4 (R8.5), canonical form as built in
// LoadGlobal: modifiers sorted alt, mod, shift; key name lowercase.
var reservedChords = map[string]bool{
	"mod+t": true, "mod+w": true, "mod+n": true, "mod+l": true, "mod+r": true, "mod+q": true,
	"mod+shift+t": true, "mod+shift+w": true, "mod+shift+n": true,
	"mod+1": true, "mod+2": true, "mod+3": true, "mod+4": true, "mod+5": true,
	"mod+6": true, "mod+7": true, "mod+8": true, "mod+9": true,
	"mod+pageup": true, "mod+pagedown": true, "mod+tab": true,
	"tab": true, "shift+tab": true,
	"alt+arrowleft": true, "alt+arrowright": true,
	"f5": true, "f11": true, "f12": true,
}

func defaultGlobal() Global {
	return Global{
		RetentionDays:  180,
		DefaultAdapter: "manual",
		OpenBrowser:    true,
		UI:             UIConfig{Motion: "auto"},
	}
}

// LoadGlobal reads Config/config.toml. A missing file means defaults. Unknown keys and
// invalid key bindings are returned as warnings and dropped; a parse error or an
// out-of-range value fails the load so that a typo cannot silently change the port.
// Paths.Config must be set: an empty value reads ./config.toml from the working directory.
// Two actions bound to the same key are both kept (per-scope collisions are resolved by the web UI).
func LoadGlobal(p Paths) (Global, []string, error) {
	path := filepath.Join(p.Config, "config.toml")
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return defaultGlobal(), nil, nil
	}
	if err != nil {
		return Global{}, nil, &core.Error{Code: core.ErrInternal, Msg: "read global config", Hint: "check permissions on ~/.config/stile/config.toml", Err: err}
	}

	g := defaultGlobal()
	md, err := toml.Decode(string(b), &g)
	if err != nil {
		return Global{}, nil, core.E(core.ErrInvalid, "config.toml does not parse: "+err.Error(), "fix ~/.config/stile/config.toml or move it aside")
	}
	var warnings []string
	for _, k := range md.Undecoded() {
		warnings = append(warnings, fmt.Sprintf("unknown key %s is ignored", k.String()))
	}

	switch {
	case g.Port < 0 || g.Port > 65535:
		return Global{}, nil, core.E(core.ErrInvalid, fmt.Sprintf("port %d is out of range", g.Port), "set port to 0..65535")
	case g.RetentionDays < 1 || g.RetentionDays > 3650:
		return Global{}, nil, core.E(core.ErrInvalid, fmt.Sprintf("retention_days %d is out of range", g.RetentionDays), "set retention_days to 1..3650")
	case !slices.Contains([]string{"auto", "full", "reduced", "off"}, g.UI.Motion):
		return Global{}, nil, core.E(core.ErrInvalid, fmt.Sprintf("ui.motion %q is not allowed", g.UI.Motion), "set ui.motion to auto, full, reduced or off")
	case !slices.Contains([]string{"claude-code", "manual"}, g.DefaultAdapter):
		return Global{}, nil, core.E(core.ErrInvalid, fmt.Sprintf("default_adapter %q is not allowed", g.DefaultAdapter), "set default_adapter to manual or claude-code")
	}

	known := make(map[string]bool, len(commandIDs))
	for _, id := range commandIDs {
		known[id] = true
	}
	actions := make([]string, 0, len(g.Keys))
	for a := range g.Keys {
		actions = append(actions, a)
	}
	sort.Strings(actions) // deterministic warning order
	kept := make(map[string]string, len(actions))
	for _, a := range actions {
		key := g.Keys[a]
		// Canonical chord: modifiers mapped to mod/shift/alt, sorted, then the lowercase key name.
		parts := strings.Split(strings.ToLower(key), "+")
		mods := make([]string, 0, len(parts)-1)
		for _, p := range parts[:len(parts)-1] {
			switch p {
			case "mod", "ctrl", "control", "cmd", "command", "meta", "ctrl/cmd":
				p = "mod"
			case "shift", "alt":
			default:
				p = "?" // an unknown modifier can never match a reserved chord
			}
			mods = append(mods, p)
		}
		slices.Sort(mods)
		reserved := reservedChords[strings.Join(append(slices.Compact(mods), parts[len(parts)-1]), "+")]
		switch {
		case !known[a]:
			warnings = append(warnings, fmt.Sprintf("unknown key binding action %q is ignored", a))
		case strings.TrimSpace(key) == "":
			warnings = append(warnings, fmt.Sprintf("key binding for %q is empty and is ignored", a))
		case reserved:
			warnings = append(warnings, fmt.Sprintf("key %q for %q is reserved by the browser and is ignored", key, a))
		default:
			kept[a] = key
		}
	}
	g.Keys = kept
	return g, warnings, nil
}
