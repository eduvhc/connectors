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

// MaxResultBytes bounds the JSON a handler returns. The SDK sends that JSON as
// structuredContent and again as escaped text, so MaxWireBytes, when positive,
// bounds the whole encoded CallToolResult; ToolCall.ResultBytes is always the
// wire size.
type Options struct {
	Name           string
	Version        string
	Instructions   string
	Logger         *slog.Logger
	MaxResultBytes int
	MaxWireBytes   int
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
	for _, existing := range s.tools {
		if existing.Name == spec.Name {
			s.mu.Unlock()
			panic(fmt.Sprintf("mcpserver: duplicate tool %q", spec.Name))
		}
	}
	s.tools = append(s.tools, spec)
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
			return nil, zero, errors.New(s.safeError(spec.Name, err))
		}
		encoded, err := json.Marshal(out)
		if err != nil {
			var zero Out
			return nil, zero, errors.New("could not encode result")
		}
		if limit := s.options.MaxResultBytes; limit > 0 && len(encoded) > limit {
			var zero Out
			return nil, zero, fmt.Errorf("result is %d bytes, over the %d byte limit; narrow the request", len(encoded), limit)
		}
		if limit := s.options.MaxWireBytes; limit > 0 {
			if wire := wireSize(encoded); wire > limit {
				var zero Out
				return nil, zero, fmt.Errorf("result is %d bytes on the wire, over the %d byte limit; narrow the request", wire, limit)
			}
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
