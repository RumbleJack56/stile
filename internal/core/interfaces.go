package core

import (
	"context"
	"time"
)

// Ports implemented outside engine.

type Publisher interface {
	Publish(topic SSEType, project ProjectID, session SessionID, data any)
}

type Adapter interface {
	Start(ctx context.Context, r TurnRequest) (Turn, error)
	Resume(ctx context.Context, r TurnRequest) (Turn, error)
}

type Turn interface {
	Stream() <-chan AgentEvent
	Cancel() error
	Wait() (TurnResult, error)
}

type SandboxPlan struct {
	Read           []string `json:"read"`
	Edit           []string `json:"edit"`
	Write          []string `json:"write"`
	SandboxRead    []string `json:"sandbox_read"`
	SandboxWrite   []string `json:"sandbox_write"`
	AllowedDomains []string `json:"allowed_domains"`
}

type TurnRequest struct {
	Session        Session       `json:"session"`
	HarnessSession string        `json:"harness_session"`
	Prompt         string        `json:"prompt"`
	MainDir        string        `json:"main_dir"`
	SessionDir     string        `json:"session_dir"`
	PluginDir      string        `json:"plugin_dir"`
	Env            []string      `json:"env"`
	Turn           int           `json:"turn"`
	Sandbox        SandboxPlan   `json:"sandbox"`
	TurnTimeout    time.Duration `json:"turn_timeout"`
	BudgetUSD      float64       `json:"budget_usd"`
}

type AgentEvent struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	Tool string `json:"tool"`
}

type TurnResult struct {
	IsError bool     `json:"is_error"`
	CostUSD float64  `json:"cost_usd"`
	Denials []string `json:"denials"`
	LogTail string   `json:"log_tail"`
}
