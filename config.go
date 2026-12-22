package teams

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	DataDir          string
	ClientID         string
	Tenant           string
	TokenURL         string
	DeviceURL        string
	AuthzURL         string
	GraphBase        string
	PresenceBase     string
	TimeZone         string
	Credentials      string
	Identity         ClientIdentity
	HTTPClient       *http.Client
	Diagnostics      io.Writer
	DebugHTTP        bool
	RequestDelay     time.Duration
	RequestJitter    time.Duration
	Now              func() time.Time
	Sleep            func(time.Duration)
	MaxResponseBytes int64
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func defaultDataDir() string {
	if value := os.Getenv("TEAMS_DATA_DIR"); value != "" {
		return value
	}
	if info, err := os.Stat("/data"); err == nil && info.IsDir() {
		return "/data"
	}
	if state := os.Getenv("XDG_STATE_HOME"); state != "" {
		return filepath.Join(state, "teams-stuff")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".local", "state", "teams-stuff")
	}
	return "/data"
}

func DefaultConfig() Config {
	return Config{
		DataDir:       defaultDataDir(),
		ClientID:      DefaultClientID,
		Tenant:        DefaultTenant,
		GraphBase:     defaultGraphBase,
		PresenceBase:  defaultPresenceBase,
		TimeZone:      envOr("TEAMS_TIMEZONE", localTimeZone()),
		Credentials:   os.Getenv("TEAMS_CREDENTIALS"),
		Identity:      DefaultIdentity(),
		DebugHTTP:     envBool("TEAMS_DEBUG_HTTP"),
		RequestDelay:  envDuration("TEAMS_REQUEST_DELAY"),
		RequestJitter: envDuration("TEAMS_REQUEST_JITTER"),
	}
}

func envBool(key string) bool {
	switch strings.ToLower(os.Getenv(key)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func envDuration(key string) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return 0
	}
	parsed, err := time.ParseDuration(value)
	if err != nil || parsed < 0 {
		return 0
	}
	return parsed
}

func localTimeZone() string {
	if tz := strings.TrimPrefix(os.Getenv("TZ"), ":"); tz != "" {
		if _, err := time.LoadLocation(tz); err == nil {
			return tz
		}
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if index := strings.Index(target, "zoneinfo/"); index >= 0 {
			name := target[index+len("zoneinfo/"):]
			if _, err := time.LoadLocation(name); err == nil {
				return name
			}
		}
	}
	name := time.Local.String()
	if name == "" || name == "Local" {
		return defaultCalendarTimezone
	}
	return name
}

func (c Config) withDefaults() Config {
	d := DefaultConfig()
	setDefault(&c.DataDir, d.DataDir)
	setDefault(&c.ClientID, d.ClientID)
	setDefault(&c.Tenant, d.Tenant)
	if c.TokenURL == "" {
		c.TokenURL = fmt.Sprintf(defaultTokenBase, c.Tenant)
	}
	if c.DeviceURL == "" {
		c.DeviceURL = fmt.Sprintf(defaultDeviceBase, c.Tenant)
	}
	setDefault(&c.AuthzURL, defaultAuthzURL)
	setDefault(&c.GraphBase, d.GraphBase)
	setDefault(&c.PresenceBase, d.PresenceBase)
	setDefault(&c.TimeZone, d.TimeZone)
	setDefault(&c.Credentials, d.Credentials)
	if c.Diagnostics == nil {
		c.Diagnostics = os.Stderr
	}
	if c.RequestDelay == 0 {
		c.RequestDelay = d.RequestDelay
	}
	if c.RequestJitter == 0 {
		c.RequestJitter = d.RequestJitter
	}
	if !c.DebugHTTP {
		c.DebugHTTP = d.DebugHTTP
	}
	c.Identity = c.Identity.withDefaults()
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Sleep == nil {
		c.Sleep = time.Sleep
	}
	if c.MaxResponseBytes <= 0 {
		c.MaxResponseBytes = DefaultMaxResponse
	}
	return c
}

func setDefault(target *string, fallback string) {
	if *target == "" {
		*target = fallback
	}
}
