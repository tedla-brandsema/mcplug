package process

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"sync"
	"time"
)

type Result struct {
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr"`
	ExitCode  int    `json:"exitCode"`
	TimedOut  bool   `json:"timedOut"`
	Truncated bool   `json:"truncated"`
}

// Run executes one argv vector within a deadline and a combined output budget.
// The pipe grace period bounds shutdown if a descendant keeps a pipe open.
func Run(ctx context.Context, command string, args []string, cwd string, timeout time.Duration, limit int) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	output := outputBudget{remaining: max(0, limit)}
	cmd := exec.CommandContext(ctx, command, args...)
	cmd.Dir = cwd
	cmd.WaitDelay = time.Second
	cmd.Stdout = &outputWriter{budget: &output, buffer: &output.stdout}
	cmd.Stderr = &outputWriter{budget: &output, buffer: &output.stderr}

	err := cmd.Run()
	result := Result{
		Stdout: output.stdout.String(), Stderr: output.stderr.String(),
		TimedOut: errors.Is(ctx.Err(), context.DeadlineExceeded), Truncated: output.truncated,
	}
	if cmd.ProcessState != nil {
		result.ExitCode = cmd.ProcessState.ExitCode()
	} else {
		result.ExitCode = -1
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	return result, err
}

type outputBudget struct {
	mu             sync.Mutex
	remaining      int
	truncated      bool
	stdout, stderr bytes.Buffer
}

type outputWriter struct {
	budget *outputBudget
	buffer *bytes.Buffer
}

func (w *outputWriter) Write(data []byte) (int, error) {
	w.budget.mu.Lock()
	defer w.budget.mu.Unlock()
	length := min(len(data), w.budget.remaining)
	w.buffer.Write(data[:length])
	w.budget.remaining -= length
	w.budget.truncated = w.budget.truncated || length < len(data)
	return len(data), nil
}
