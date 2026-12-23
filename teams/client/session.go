package client

import (
	"net/http"
	"net/http/cookiejar"
)

type Session struct {
	cfg        Config
	httpClient *http.Client
	telemetry  *sessionTelemetry
}

func NewSession(cfg Config) *Session {
	cfg = cfg.withDefaults()
	client := cfg.HTTPClient
	if client == nil {
		jar, _ := cookiejar.New(nil)
		client = &http.Client{
			Timeout: defaultHTTPTimeout,
			Jar:     jar,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &Session{cfg: cfg, httpClient: client, telemetry: currentSessionTelemetry()}
}
