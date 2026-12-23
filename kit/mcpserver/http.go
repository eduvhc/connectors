package mcpserver

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultHTTPAddr      = "127.0.0.1:8765"
	defaultMinTokenBytes = 16
	defaultMaxBodyBytes  = 1 << 20
	maxHeaderBytes       = 64 << 10
)

type HTTPOptions struct {
	Addr           string
	TokenEnv       string
	TokenFileEnv   string
	HealthPath     string
	SessionTimeout time.Duration

	AllowNonLoopback    bool
	MinTokenLength      int
	MaxRequestBodyBytes int64
}

func (s *Server) HTTPHandler(options HTTPOptions) (http.Handler, error) {
	token, err := s.loadBearerToken(options)
	if err != nil {
		return nil, err
	}
	healthPath := options.HealthPath
	if healthPath == "" {
		healthPath = "/healthz"
	}
	sessionTimeout := options.SessionTimeout
	if sessionTimeout <= 0 {
		sessionTimeout = 30 * time.Minute
	}
	maxBody := options.MaxRequestBodyBytes
	if maxBody == 0 {
		maxBody = defaultMaxBodyBytes
	}
	streamable := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server {
		return s.server
	}, &sdk.StreamableHTTPOptions{
		JSONResponse:        true,
		SessionTimeout:      sessionTimeout,
		MaxRequestBodyBytes: maxBody,
	})
	verify := func(_ context.Context, presented string, _ *http.Request) (*auth.TokenInfo, error) {
		if subtle.ConstantTimeCompare([]byte(presented), []byte(token)) != 1 {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{UserID: "operator"}, nil
	}
	authenticated := auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{
		AllowMissingExpiration: true,
	})(http.NewCrossOriginProtection().Handler(streamable))
	mux := http.NewServeMux()
	mux.HandleFunc(healthPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.Handle("/mcp", authenticated)
	return mux, nil
}

func (s *Server) ServeHTTP(ctx context.Context, options HTTPOptions) error {
	if options.MinTokenLength == 0 {
		options.MinTokenLength = defaultMinTokenBytes
	}
	handler, err := s.HTTPHandler(options)
	if err != nil {
		return err
	}
	address := strings.TrimSpace(options.Addr)
	if address == "" {
		address = defaultHTTPAddr
	}
	if strings.HasPrefix(address, ":") {
		address = "127.0.0.1" + address
	}
	if !options.AllowNonLoopback && !loopbackAddress(address) {
		return fmt.Errorf("refusing to listen on %q: it is not a loopback address; set AllowNonLoopback to serve beyond this machine", address)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    maxHeaderBytes,
	}
	result := make(chan error, 1)
	go func() {
		result <- server.Serve(listener)
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		shutdownErr := server.Shutdown(shutdownCtx)
		serveErr := <-result
		if errors.Is(serveErr, http.ErrServerClosed) {
			serveErr = nil
		}
		if shutdownErr != nil {
			return shutdownErr
		}
		return serveErr
	case serveErr := <-result:
		if errors.Is(serveErr, http.ErrServerClosed) {
			return nil
		}
		return serveErr
	}
}
