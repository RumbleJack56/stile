package checks

import (
	"context"

	"stile/internal/config"
	"stile/internal/core"
)

// RunOpts carries the per-project and per-check settings of one Run call.
type RunOpts struct {
	Sandbox string            // "none" | "bwrap" (per-project from stile.toml)
	RunIDs  []core.CheckRunID // parallel to cmds; writes <LogDir>/<ck_run>.log when set
	LogDir  string            // SessionDir/checks
}

// Runner runs one check or setup command list. One shared Runner serves all sessions.
type Runner interface {
	Run(ctx context.Context, dir string, cmds []config.Check, env []string, opts RunOpts,
		on func(core.CheckResult)) []core.CheckResult
}
