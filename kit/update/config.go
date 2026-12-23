package update

import (
	"os"
	"strings"
)

type Config struct {
	Repo       string
	TagPrefix  string
	Binary     string
	Version    string
	UpdateDir  string
	Max        string
	AllowWrite bool
	Getenv     func(string) string
}

func (c Config) resolved() Config {
	if c.Getenv == nil {
		c.Getenv = os.Getenv
	}
	if c.UpdateDir == "" {
		c.UpdateDir = strings.TrimSpace(c.Env(updateDirSuffix))
	}
	if c.Max == "" {
		c.Max = strings.TrimSpace(c.Env(updateMaxSuffix))
	}
	c.AllowWrite = c.AllowWrite || allowedByEnv(c)
	c.Version = ResolveVersion(c.Version)
	return c
}

func (c Config) EnvName(suffix string) string {
	return strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(c.Binary)) + "_" + suffix
}

func (c Config) Env(suffix string) string {
	getenv := c.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	return getenv(c.EnvName(suffix))
}

func allowedByEnv(cfg Config) bool {
	switch strings.ToLower(strings.TrimSpace(cfg.Env(allowSuffix))) {
	case "1", "true", "yes":
		return true
	}
	return false
}
