package client

import (
	"net/http"
	"net/http/cookiejar"
	"sync"
	"time"

	"github.com/eduvhc/connectors/kit/cliapp"
)

type Session struct {
	cfg        Config
	httpClient *http.Client
	telemetry  *sessionTelemetry
	writeFile  func(path string, data []byte) error
	lockWait   time.Duration
	pendingMu  sync.Mutex
	pending    *TokenDocument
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
	return &Session{
		cfg:        cfg,
		httpClient: client,
		telemetry:  currentSessionTelemetry(),
		writeFile:  cliapp.WritePrivateFile,
		lockWait:   defaultLockWait,
	}
}
