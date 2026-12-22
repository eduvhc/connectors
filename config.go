package teams

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	DefaultClientID    = "1fec8e78-bce4-4aaf-ab1b-5451cc387264"
	DefaultTenant      = "organizations"
	DefaultUserAgent   = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0 Teams/24295.605.3225.8804/49"
	DefaultAcceptLang  = "en-US,en;q=0.9"
	DefaultMargin      = 300
	DefaultMaxResponse = 16 << 20
	AudienceSpaces     = "https://api.spaces.skype.com"
	AudienceGraph      = "https://graph.microsoft.com"
	defaultGraphBase   = "https://graph.microsoft.com/v1.0"
	defaultAuthzURL    = "https://authsvc.teams.microsoft.com/v1.0/authz"
	defaultTokenBase   = "https://login.microsoftonline.com/%s/oauth2/v2.0/token"
	defaultDeviceBase  = "https://login.microsoftonline.com/%s/oauth2/v2.0/devicecode"
)

type Config struct {
	DataDir          string
	ClientID         string
	Tenant           string
	TokenURL         string
	DeviceURL        string
	AuthzURL         string
	GraphBase        string
	TimeZone         string
	Credentials      string
	CredentialsFile  string
	HTTPClient       *http.Client
	Now              func() time.Time
	Sleep            func(time.Duration)
	UserAgent        string
	AcceptLanguage   string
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
		DataDir:         defaultDataDir(),
		ClientID:        envOr("TEAMS_CLIENT_ID", DefaultClientID),
		Tenant:          envOr("TEAMS_TENANT", DefaultTenant),
		GraphBase:       defaultGraphBase,
		TimeZone:        envOr("TEAMS_TIMEZONE", localTimeZone()),
		Credentials:     os.Getenv("TEAMS_CREDENTIALS"),
		CredentialsFile: os.Getenv("TEAMS_CREDENTIALS_FILE"),
		UserAgent:       DefaultUserAgent,
		AcceptLanguage:  DefaultAcceptLang,
	}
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
		return "UTC"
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
	setDefault(&c.TimeZone, d.TimeZone)
	setDefault(&c.Credentials, d.Credentials)
	setDefault(&c.CredentialsFile, d.CredentialsFile)
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Sleep == nil {
		c.Sleep = time.Sleep
	}
	setDefault(&c.UserAgent, d.UserAgent)
	setDefault(&c.AcceptLanguage, d.AcceptLanguage)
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
