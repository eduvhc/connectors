package mcpserver

import (
	"context"
	"crypto/subtle"
	"net/http"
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
