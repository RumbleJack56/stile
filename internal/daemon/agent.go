package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	agentPIDEnv        = "CLAUDE_PID"
	agentChatEnv       = "CLAUDE_CODE_SESSION_ID"
	psLimit            = 5 * time.Second
	psStartLayout      = "Mon Jan 2 15:04:05 2006"
	psColumnCount      = 9
	startTimeTolerance = time.Minute
	wrapperMaxAge      = 5 * time.Second
)

var shells = []string{"sh", "ash", "bash", "csh", "dash", "fish", "ksh", "tcsh", "zsh"}

type Agent struct {
	PID     int       `json:"pid"`
	Started time.Time `json:"started,omitzero"`
	Chat    string    `json:"chat,omitempty"`
	Since   time.Time `json:"since,omitzero"`
	Note    string    `json:"note,omitempty"`
}

type process struct {
	parent  int
	started time.Time
	command string
}

type processTable map[int]process

func readProcesses(pids ...int) (processTable, error) {
	list := make([]string, len(pids))
	for index, pid := range pids {
		list[index] = strconv.Itoa(pid)
	}
	ctx, cancel := context.WithTimeout(context.Background(), psLimit)
	defer cancel()
	command := exec.CommandContext(ctx, "ps", "-o", "pid=", "-o", "ppid=", "-o", "stat=", "-o", "lstart=", "-o", "comm=", "-p", strings.Join(list, ","))
	command.Env = append(os.Environ(), "LC_ALL=C", "TZ=UTC")
	output, err := command.Output()
	var exit *exec.ExitError
	noneFound := errors.As(err, &exit) && exit.ExitCode() == 1 && len(exit.Stderr) == 0
	if err != nil && !noneFound {
		return nil, fmt.Errorf("ps: %w", err)
	}

	table := processTable{}
	for line := range strings.Lines(string(output)) {
		columns := strings.Fields(line)
		if len(columns) < psColumnCount || strings.HasPrefix(columns[2], "Z") {
			continue
		}
		pid, pidErr := strconv.Atoi(columns[0])
		parent, parentErr := strconv.Atoi(columns[1])
		started, startErr := time.Parse(psStartLayout, strings.Join(columns[3:8], " "))
		if err := errors.Join(pidErr, parentErr, startErr); err != nil {
			return nil, fmt.Errorf("ps: %w", err)
		}
		table[pid] = process{parent: parent, started: started, command: strings.Join(columns[8:], " ")}
	}
	return table, nil
}

func readProcess(pid int) (process, bool) {
	table, _ := readProcesses(pid)
	found, ok := table[pid]
	return found, ok
}

func (t processTable) running(agents []Agent) []Agent {
	running := []Agent{}
	for _, agent := range agents {
		if found, ok := t[agent.PID]; ok && found.startedWith(agent) {
			running = append(running, agent)
		}
	}
	return running
}

func (p process) startedWith(agent Agent) bool {
	return p.started.Sub(agent.Started).Abs() < startTimeTolerance
}

func (p process) onlyRunsThisCommand() bool {
	shell := slices.Contains(shells, strings.TrimPrefix(filepath.Base(p.command), "-"))
	return shell || time.Since(p.started) < wrapperMaxAge
}

func CurrentAgent() Agent {
	agent := Agent{Chat: os.Getenv(agentChatEnv)}
	if pid, err := strconv.Atoi(os.Getenv(agentPIDEnv)); err == nil {
		if found, ok := readProcess(pid); ok {
			agent.PID, agent.Started = pid, found.started
			return agent
		}
	}
	for pid := os.Getppid(); pid > 1; {
		found, ok := readProcess(pid)
		if !ok {
			break
		}
		if !found.onlyRunsThisCommand() {
			agent.PID, agent.Started = pid, found.started
			break
		}
		pid = found.parent
	}
	return agent
}

func (a Agent) is(other Agent) bool {
	sameChat := a.Chat != "" && a.Chat == other.Chat
	sameProcess := a.PID != 0 && a.PID == other.PID && a.Started.Sub(other.Started).Abs() < startTimeTolerance
	return sameChat || sameProcess
}

func (a Agent) others(agents []Agent) []Agent {
	return slices.DeleteFunc(slices.Clone(agents), a.is)
}
