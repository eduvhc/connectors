package update

import (
	"errors"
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
	SmokeArgs  []string
	Getenv     func(string) string
}

func (c Config) resolved() Config {
	if c.Getenv == nil {
		c.Getenv = os.Getenv
	}
	if c.UpdateDir == "" {
		c.UpdateDir = strings.TrimSpace(c.env(updateDirSuffix))
	}
	if c.Max == "" {
		c.Max = strings.TrimSpace(c.env(updateMaxSuffix))
	}
	c.AllowWrite = c.AllowWrite || allowedByEnv(c)
	c.Version = ResolveVersion(c.Version)
	return c
}

func (c Config) envName(suffix string) string {
	return strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(c.Binary)) + "_" + suffix
}

func (c Config) env(suffix string) string {
	getenv := c.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	return getenv(c.envName(suffix))
}

func allowedByEnv(cfg Config) bool {
	switch strings.ToLower(strings.TrimSpace(cfg.env(allowSuffix))) {
	case "1", "true", "yes":
		return true
	}
	return false
}

func (c Config) validate() error {
	owner, repo, found := strings.Cut(c.Repo, "/")
	if !found || owner == "" || repo == "" || strings.Contains(repo, "/") {
		return errors.New("update repo must be owner/name")
	}
	if strings.TrimSpace(c.TagPrefix) == "" {
		return errors.New("update tag prefix is required")
	}
	if strings.TrimSpace(c.Binary) == "" {
		return errors.New("update binary name is required")
	}
	return nil
}
