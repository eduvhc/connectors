package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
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
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, command.Path, command.Args...)
	cmd.Env = command.Env
	if cmd.Env == nil {
		cmd.Env = []string{}
	}
	cmd.Dir = command.Dir
	cmd.Stdin = nil
	stdout := &limitedBuffer{limit: maxOutput}
	stderr := &limitedBuffer{limit: maxErrorText * 4}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("command timed out after %s", timeout)
	}
	if stdout.over {
		return nil, ErrOutputTooLarge
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, &Error{ExitCode: exitErr.ExitCode(), Stderr: Redact(stderr.String())}
		}
		return nil, err
	}
	return stdout.Bytes(), nil
}

var secretLike = regexp.MustCompile(`(?i)(bearer\s+|token["'=:\s]+|secret["'=:\s]+)[A-Za-z0-9._~+/=-]{8,}|ya29\.[A-Za-z0-9._-]+|1//[A-Za-z0-9._-]{20,}|eyJ[A-Za-z0-9._-]{20,}`)

func Redact(text string) string {
	text = strings.TrimSpace(secretLike.ReplaceAllString(text, "[redacted]"))
	if len(text) > maxErrorText {
		text = text[:maxErrorText] + "…"
	}
	return text
}

type limitedBuffer struct {
	buffer bytes.Buffer
	limit  int
	over   bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	room := b.limit - b.buffer.Len()
	if room <= 0 {
		b.over = true
		return len(p), nil
	}
	if len(p) > room {
		b.over = true
		_, _ = b.buffer.Write(p[:room])
		return len(p), nil
	}
	return b.buffer.Write(p)
}

func (b *limitedBuffer) Bytes() []byte {
	return b.buffer.Bytes()
}

func (b *limitedBuffer) String() string {
	return b.buffer.String()
}

var _ io.Writer = (*limitedBuffer)(nil)
