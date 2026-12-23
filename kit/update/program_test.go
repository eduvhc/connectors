package update

import (
	"flag"
	"testing"
)

var testProgram = Program{Repo: "eduvhc/connectors", TagPrefix: "teams/v", Binary: "tms"}

func TestProgramConfig(t *testing.T) {
	cfg := testProgram.Config("0.6.0")
	if cfg.Repo != "eduvhc/connectors" || cfg.TagPrefix != "teams/v" || cfg.Binary != "tms" || cfg.Version != "0.6.0" {
		t.Fatalf("config = %+v", cfg)
	}
}

func TestRunResolvesVersionAndRunsProgram(t *testing.T) {
	withBuildInfo(t, "v0.9.0", true)
	t.Setenv("TMS_UPDATE_DIR", "")
	got := ""
	code := Run(testProgram, "dev", func(version string) int {
		got = version
		return 3
	})
	if code != 3 || got != "0.9.0" {
		t.Fatalf("code=%d version=%q", code, got)
	}
}

func TestBindFlags(t *testing.T) {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	flags := BindFlags(fs, testProgram)
	if err := fs.Parse([]string{"--allow-update", "--update-max", "0.7"}); err != nil {
		t.Fatal(err)
	}
	cfg := flags.Config("0.6.0")
	if !cfg.AllowWrite || cfg.Max != "0.7" || cfg.Binary != "tms" || !flags.ValueFlags()["update-max"] {
		t.Fatalf("cfg = %+v", cfg)
	}
	if fs.Lookup("allow-update").Usage != "expose update_apply and update_rollback (or set TMS_ALLOW_UPDATE=1)" {
		t.Fatalf("usage = %q", fs.Lookup("allow-update").Usage)
	}
}
