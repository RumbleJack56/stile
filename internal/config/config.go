package config

import (
	"fmt"
	"time"
)

// Duration is a TOML string such as "5m" parsed with time.ParseDuration.
// Zero and negative durations are rejected.
type Duration time.Duration

// UnmarshalText implements encoding.TextUnmarshaler for TOML decoding.
func (d *Duration) UnmarshalText(b []byte) error {
	v, err := time.ParseDuration(string(b))
	if err != nil {
		return err
	}
	if v <= 0 {
		return fmt.Errorf("duration %q must be positive", b)
	}
	*d = Duration(v)
	return nil
}

// Std returns the duration as a time.Duration.
func (d Duration) Std() time.Duration { return time.Duration(d) }

// Config is the typed model of one stile.toml.
type Config struct {
	Project ProjectConfig `toml:"project"`
	Setup   Setup         `toml:"setup"`
	Checks  []Check       `toml:"checks"`
	Review  Review        `toml:"review"`
	Rules   Rules         `toml:"rules"`
	Driver  Driver        `toml:"driver"`
	Run     Run           `toml:"run"`
}

type ProjectConfig struct {
	Name       string `toml:"name"`        // default: base name of the repo directory
	BaseBranch string `toml:"base_branch"` // default "": current HEAD branch at session creation
}

type Setup struct {
	Commands  []string `toml:"commands"`  // default empty
	Link      []string `toml:"link"`      // default empty
	Copy      []string `toml:"copy"`      // default empty
	Retrigger []string `toml:"retrigger"` // doublestar globs, default empty
	Timeout   Duration `toml:"timeout"`   // default 5m
}

type Check struct {
	Name     string   `toml:"name"`     // required; ^[a-z][a-z0-9_-]{0,39}$; unique
	Cmd      string   `toml:"cmd"`      // required; run with /bin/sh -c
	Timeout  Duration `toml:"timeout"`  // default 5m
	Required bool     `toml:"required"` // default true
}

type Review struct {
	MaxHunkLines  int      `toml:"max_hunk_lines"` // default 40; 1..10000
	Order         []string `toml:"order"`          // default nil = section 03 built-in grouping
	GroupDistance int      `toml:"group_distance"` // default 8; 0..50
	Lookahead     int      `toml:"lookahead"`      // default 1; 0..10 (D14)
}

type Rules struct {
	Paths             []string `toml:"paths"`               // default ["CLAUDE.md", ".claude/rules/**"]
	EvidenceMinEvents int      `toml:"evidence_min_events"` // default 3; 1..100
	EvidenceMinTasks  int      `toml:"evidence_min_tasks"`  // default 2; 1..100
}

// Driver's tool allowlist is fixed in code (RS17), so it is not configured here.
type Driver struct {
	Adapter        string   `toml:"adapter"`         // "" (inherit global) | "manual" | "claude-code"
	TurnTimeout    Duration `toml:"turn_timeout"`    // default 30m; 1m..24h (used when adapter = "claude-code")
	MaxBudgetUSD   float64  `toml:"max_budget_usd"`  // default 10; 0 = no cap (used when adapter = "claude-code")
	AllowedDomains []string `toml:"allowed_domains"` // default []; becomes sandbox.network.allowedDomains; "*" rejected
}

type Run struct {
	Sandbox string `toml:"sandbox"` // "none" | "bwrap"; default "none" (S8)
}

// Defaults returns a Config with every default filled in.
func Defaults() Config {
	return Config{
		Setup:  Setup{Timeout: Duration(5 * time.Minute)},
		Review: Review{MaxHunkLines: 40, GroupDistance: 8, Lookahead: 1},
		Rules:  Rules{Paths: []string{"CLAUDE.md", ".claude/rules/**"}, EvidenceMinEvents: 3, EvidenceMinTasks: 2},
		Driver: Driver{TurnTimeout: Duration(30 * time.Minute), MaxBudgetUSD: 10},
		Run:    Run{Sandbox: "none"},
	}
}
