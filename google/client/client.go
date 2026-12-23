package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/eduvhc/connectors/kit/command"
)

type Runner interface {
	Output(ctx context.Context, cmd command.Command) ([]byte, error)
}

type execRunner struct{}

func (execRunner) Output(ctx context.Context, cmd command.Command) ([]byte, error) {
	return command.Output(ctx, cmd)
}

type Client struct {
	Path    string
	Env     []string
	Timeout time.Duration
	Runner  Runner
}

func New(path string, env []string) *Client {
	return &Client{Path: path, Env: env, Timeout: 60 * time.Second, Runner: execRunner{}}
}

type Call struct {
	Service     string
	Resource    string
	SubResource string
	Method      string
	Params      any
	Body        any
	Output      string
}

type APIError struct {
	Code    int
	Message string
}

func (e *APIError) Error() string {
	if e.Code != 0 {
		return fmt.Sprintf("Google returned %d: %s", e.Code, e.Message)
	}
	return e.Message
}

var ErrSignIn = errors.New("the Google sign-in is missing or expired; sign in again on the operator's machine")

func (c *Client) Args(call Call) ([]string, error) {
	args := []string{call.Service, call.Resource}
	if call.SubResource != "" {
		args = append(args, call.SubResource)
	}
	args = append(args, call.Method)
	if call.Params != nil {
		encoded, err := json.Marshal(call.Params)
		if err != nil {
			return nil, err
		}
		args = append(args, "--params", string(encoded))
	}
	if call.Body != nil {
		encoded, err := json.Marshal(call.Body)
		if err != nil {
			return nil, err
		}
		args = append(args, "--json", string(encoded))
	}
	if call.Output != "" {
		args = append(args, "--output", call.Output)
	}
	return args, nil
}

func (c *Client) Do(ctx context.Context, call Call, out any) error {
	args, err := c.Args(call)
	if err != nil {
		return err
	}
	data, err := c.Runner.Output(ctx, command.Command{Path: c.Path, Args: args, Env: c.Env, Timeout: c.Timeout})
	if err != nil {
		var failed *command.Error
		if errors.As(err, &failed) {
			return classify(failed.Stderr)
		}
		return err
	}
	if apiErr := errorFromBody(data); apiErr != nil {
		return apiErr
	}
	if out == nil || len(strings.TrimSpace(string(data))) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("could not read the gws result: %w", err)
	}
	return nil
}

func errorFromBody(data []byte) error {
	var envelope struct {
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &envelope) != nil || envelope.Error == nil {
		return nil
	}
	return classifyAPI(envelope.Error.Code, envelope.Error.Message)
}

func classify(stderr string) error {
	if index := strings.Index(stderr, "error["); index > 0 {
		stderr = stderr[index:]
	}
	if body := strings.TrimSpace(stderr); strings.HasPrefix(body, "{") {
		if err := errorFromBody([]byte(body)); err != nil {
			return err
		}
	}
	lower := strings.ToLower(stderr)
	if strings.Contains(lower, "error[auth]") || strings.Contains(lower, "invalid_grant") || strings.Contains(lower, "no credentials") || strings.Contains(lower, "unauthenticated") {
		return ErrSignIn
	}
	return &APIError{Message: command.Redact(stderr)}
}

func classifyAPI(code int, message string) error {
	if code == 401 || strings.Contains(strings.ToLower(message), "invalid_grant") {
		return ErrSignIn
	}
	return &APIError{Code: code, Message: command.Redact(message)}
}

func TempFile(pattern string) (string, func(), error) {
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", nil, err
	}
	name := file.Name()
	_ = file.Close()
	return name, func() { _ = os.Remove(name) }, nil
}
