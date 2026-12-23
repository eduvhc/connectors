package update

import (
	"context"
	"fmt"
	"runtime"
	"time"
)

type Updater struct {
	cfg       Config
	version   string
	goos      string
	goarch    string
	source    Source
	installer Installer
	now       func() time.Time
	smoke     func(ctx context.Context, binary []byte, args []string) error
}

type Option func(*Updater)

func WithSource(source Source) Option {
	return func(u *Updater) { u.source = source }
}

func WithInstaller(installer Installer) Option {
	return func(u *Updater) { u.installer = installer }
}

func New(cfg Config, options ...Option) *Updater {
	cfg = cfg.resolved()
	u := &Updater{
		cfg:       cfg,
		version:   cfg.Version,
		goos:      runtime.GOOS,
		goarch:    runtime.GOARCH,
		source:    NewGitHubSource(cfg, cfg.Version),
		installer: NewFileInstaller(cfg),
		now:       time.Now,
	}
	for _, option := range options {
		option(u)
	}
	return u
}

func (u *Updater) Config() Config {
	return u.cfg
}

func (u *Updater) resolveTarget() (Target, error) {
	if !supportsPlatform(u.goos, u.goarch) {
		return Target{}, fmt.Errorf("%w: %s/%s", ErrUnsupportedPlatform, u.goos, u.goarch)
	}
	return u.installer.Resolve()
}

func (u *Updater) updateCommand(method InstallMethod) string {
	switch method {
	case InstallMise:
		return "mise upgrade github:" + u.cfg.Repo
	case InstallHomebrew:
		return "brew upgrade " + u.cfg.Binary
	case InstallNix:
		return "nix profile upgrade " + u.cfg.Binary
	}
	return ""
}

func (u *Updater) base(version string, target Target) Result {
	return Result{
		CurrentVersion: version,
		InstallMethod:  target.Method,
		UpdateCommand:  u.updateCommand(target.Method),
		Max:            u.cfg.Max,
	}
}

func (u *Updater) refuse(target Target) error {
	switch target.Method {
	case InstallDirect:
		return nil
	case InstallReadOnly:
		return &ManagedInstallError{
			Method: target.Method,
			Hint:   fmt.Sprintf("set %s to a writable directory", u.cfg.envName(updateDirSuffix)),
		}
	}
	return &ManagedInstallError{Method: target.Method, Command: u.updateCommand(target.Method)}
}
