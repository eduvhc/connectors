package update

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func (u *Updater) smokeTest(ctx context.Context, target Target, binary []byte) error {
	args := u.cfg.SmokeArgs
	if args == nil {
		args = []string{"--version"}
	}
	if len(args) == 0 {
		return nil
	}
	if u.smoke != nil {
		return u.smoke(ctx, binary, args)
	}
	return smokeTest(ctx, filepath.Dir(target.Path), binary, args)
}

func smokeTest(ctx context.Context, dir string, binary []byte, args []string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return readOnlyOr(err, Target{Path: filepath.Join(dir, "x")}, "create update directory")
	}
	staged, err := os.CreateTemp(dir, ".smoke-*")
	if err != nil {
		return readOnlyOr(err, Target{Path: filepath.Join(dir, "x")}, "stage smoke test")
	}
	name := staged.Name()
	defer os.Remove(name)
	if _, err := staged.Write(binary); err != nil {
		_ = staged.Close()
		return fmt.Errorf("stage smoke test: %w", err)
	}
	if err := staged.Chmod(0o700); err != nil {
		_ = staged.Close()
		return fmt.Errorf("stage smoke test: %w", err)
	}
	if err := staged.Close(); err != nil {
		return fmt.Errorf("stage smoke test: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, smokeTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, name, args...)
	command.Env = []string{"PATH=" + os.Getenv("PATH")}
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf("downloaded binary failed its smoke test (%s): %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(output[:min(len(output), 200)])))
	}
	return nil
}
