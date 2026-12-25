package gitdeps

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	quickLimit  = 20 * time.Second
	glanceLimit = 5 * time.Second
	SlowLimit   = 2 * time.Minute
	stopGrace   = 2 * time.Second
)

type gitCommand struct {
	limit   time.Duration
	options []string
	env     []string
	input   string
	output  *os.File
}

var ErrTooSlow = errors.New("did not finish")

var (
	quick    = gitCommand{limit: quickLimit}
	readOnly = gitCommand{limit: quickLimit, options: []string{"--no-optional-locks", "-c", "core.quotePath=false"}}
	glance   = gitCommand{limit: glanceLimit, options: readOnly.options}
	slow     = gitCommand{limit: SlowLimit}
)

func (g gitCommand) run(dir, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), g.limit)
	defer cancel()
	command := exec.CommandContext(ctx, "git", slices.Concat([]string{"-C", dir}, g.options, []string{name}, args)...)
	command.Env = slices.Concat(os.Environ(), []string{"GIT_TERMINAL_PROMPT=0"}, g.env)
	command.Stdin = strings.NewReader(g.input)
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGTERM) }
	command.WaitDelay = stopGrace

	var output []byte
	var err error
	if g.output == nil {
		output, err = command.Output()
	} else {
		command.Stdout, command.Stderr = g.output, g.output
		err = command.Run()
	}
	if err == nil || errors.Is(err, exec.ErrWaitDelay) {
		return string(output), nil
	}
	if ctx.Err() != nil {
		syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		return "", fmt.Errorf("git %s %w within %.0f seconds and was stopped", name, ErrTooSlow, g.limit.Seconds())
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		err = fmt.Errorf("git said: %s", strings.TrimSpace(string(exit.Stderr)))
	}
	return string(output), err
}

func foundNothing(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 1
}
