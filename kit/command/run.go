package command

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"
)

const (
	waitDelay        = 2 * time.Second
	defaultTimeout   = 60 * time.Second
	defaultMaxOutput = 1 << 20
	maxErrorText     = 500
)

type Command struct {
	Path      string
	Args      []string
	Env       []string
	Dir       string
	Timeout   time.Duration
	MaxOutput int
}

type Error struct {
	ExitCode int
	Stderr   string
}

func (e *Error) Error() string {
	if e.Stderr == "" {
		return fmt.Sprintf("command failed with exit code %d", e.ExitCode)
	}
	return e.Stderr
}

var errTimeout = errors.New("command timed out")

var ErrOutputTooLarge = errors.New("command output is over the limit; narrow the request")

func Output(ctx context.Context, command Command) ([]byte, error) {
	if !filepath.IsAbs(command.Path) {
		return nil, fmt.Errorf("command path %q must be absolute", command.Path)
	}
	timeout := command.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	maxOutput := command.MaxOutput
	if maxOutput <= 0 {
		maxOutput = defaultMaxOutput
	}
	runCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	timer := time.AfterFunc(timeout, func() { cancel(errTimeout) })
	defer timer.Stop()
	cmd := exec.CommandContext(runCtx, command.Path, command.Args...)
	configureProcess(cmd)
	cmd.WaitDelay = waitDelay
	cmd.Env = command.Env
	if cmd.Env == nil {
		cmd.Env = []string{}
	}
	cmd.Dir = command.Dir
	cmd.Stdin = nil
	stdout := &limitedBuffer{limit: maxOutput, onOver: func() { cancel(ErrOutputTooLarge) }}
	stderr := &limitedBuffer{limit: maxErrorText * 4}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	if stdout.over {
		return nil, ErrOutputTooLarge
	}
	if err == nil {
		return stdout.Bytes(), nil
	}
	if errors.Is(context.Cause(runCtx), errTimeout) {
		return nil, fmt.Errorf("command timed out after %s", timeout)
	}
	if ctx.Err() != nil {
		return nil, fmt.Errorf("command canceled: %w", ctx.Err())
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return nil, &Error{ExitCode: exitErr.ExitCode(), Stderr: Redact(stderr.String())}
	}
	return nil, err
}
