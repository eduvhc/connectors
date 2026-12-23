package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"sync"
	"time"

	"github.com/eduvhc/connectors/kit/update"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const defaultMaxResultBytes = 16 << 10

type Options struct {
	Name           string
	Version        string
	Instructions   string
	Logger         *slog.Logger
	MaxResultBytes int
	ErrorText      func(error) string
	Observe        func(context.Context, ToolCall)
	Update         *update.Config
}

type ToolSpec struct {
	Name        string
	Description string
	Source      string
	Write       bool
	Destructive bool
}

type ToolCall struct {
	Name        string
	Duration    time.Duration
	ResultBytes int
	Failed      bool
}

type Handler[In, Out any] func(context.Context, In) (Out, error)

type Fault struct {
	Message string
}

func (f Fault) Error() string {
	return f.Message
}

func Faultf(format string, args ...any) error {
	return Fault{Message: fmt.Sprintf(format, args...)}
}

type Server struct {
	options Options
	server  *sdk.Server
	mu      sync.RWMutex
	tools   []ToolSpec
	inputs  map[string]reflect.Type
}

func New(options Options) *Server {
	if options.Name == "" {
		options.Name = "toolkit"
	}
	if options.Version == "" {
		options.Version = "dev"
	}
	if options.MaxResultBytes == 0 {
		options.MaxResultBytes = defaultMaxResultBytes
	}
	if options.ErrorText == nil {
		options.ErrorText = func(err error) string { return err.Error() }
	}
	server := &Server{
		options: options,
		inputs:  map[string]reflect.Type{},
	}
	server.server = sdk.NewServer(&sdk.Implementation{
		Name:    options.Name,
		Version: options.Version,
	}, &sdk.ServerOptions{
		Instructions: options.Instructions,
		Logger:       options.Logger,
	})
	server.server.AddReceivingMiddleware(server.observeCalls, server.coerceIntegers)
	if options.Update != nil {
		registerUpdate(server, update.New(*options.Update))
	}
	return server
}

func AddTool[In, Out any](s *Server, spec ToolSpec, handler Handler[In, Out]) {
	inputType := reflect.TypeOf((*In)(nil)).Elem()
	s.mu.Lock()
	replaced := false
	for index := range s.tools {
		if s.tools[index].Name == spec.Name {
			s.tools[index] = spec
			replaced = true
			break
		}
	}
	if !replaced {
		s.tools = append(s.tools, spec)
	}
	s.inputs[spec.Name] = inputType
	s.mu.Unlock()

	readOnly := !spec.Write
	openWorld := true
	destructive := spec.Write && spec.Destructive
	tool := &sdk.Tool{
		Name:        spec.Name,
		Description: spec.Description,
		Annotations: &sdk.ToolAnnotations{
			ReadOnlyHint:    readOnly,
			OpenWorldHint:   &openWorld,
			DestructiveHint: &destructive,
		},
	}
	wrapped := func(ctx context.Context, _ *sdk.CallToolRequest, input In) (*sdk.CallToolResult, Out, error) {
		out, err := handler(ctx, input)
		if err != nil {
			var zero Out
			return nil, zero, errors.New(s.safeError(err))
		}
		encoded, err := json.Marshal(out)
		if err != nil {
			var zero Out
			return nil, zero, errors.New("could not encode result")
		}
		if s.options.MaxResultBytes > 0 && len(encoded) > s.options.MaxResultBytes {
			var zero Out
			return nil, zero, fmt.Errorf("result is %d bytes, over the %d byte limit; narrow the request", len(encoded), s.options.MaxResultBytes)
		}
		return nil, out, nil
	}
	sdk.AddTool(s.server, tool, wrapped)
}

func (s *Server) Tools() []ToolSpec {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]ToolSpec(nil), s.tools...)
}

func (s *Server) safeError(err error) string {
	var fault Fault
	if errors.As(err, &fault) {
		return fault.Message
	}
	return s.options.ErrorText(err)
}

func (s *Server) observe(ctx context.Context, call ToolCall) {
	if s.options.Observe != nil {
		s.options.Observe(ctx, call)
	}
}

func (s *Server) observeCalls(next sdk.MethodHandler) sdk.MethodHandler {
	return func(ctx context.Context, method string, req sdk.Request) (sdk.Result, error) {
		if method != "tools/call" || !sdk.HasParams(req) {
			return next(ctx, method, req)
		}
		params, ok := req.GetParams().(*sdk.CallToolParamsRaw)
		if !ok || params == nil {
			return next(ctx, method, req)
		}
		started := time.Now()
		result, err := next(ctx, method, req)
		call := ToolCall{Name: params.Name, Duration: time.Since(started)}
		if err != nil {
			call.Failed = true
		} else if toolResult, ok := result.(*sdk.CallToolResult); ok {
			call.Failed = toolResult.IsError
			if encoded, encodeErr := json.Marshal(toolResult); encodeErr == nil {
				call.ResultBytes = len(encoded)
			}
		}
		s.observe(ctx, call)
		return result, err
	}
}

func (s *Server) ServeStdio(ctx context.Context) error {
	return s.server.Run(ctx, &sdk.StdioTransport{})
}
