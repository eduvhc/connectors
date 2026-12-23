package update

import "testing"

func TestConfigReadsEnvironment(t *testing.T) {
	env := map[string]string{"GMCP_UPDATE_DIR": " /data/bin ", "GMCP_UPDATE_MAX": "1.4", "GMCP_ALLOW_UPDATE": "1"}
	cfg := Config{Binary: "gmcp", Version: "0.1.0", Getenv: func(name string) string { return env[name] }}.resolved()
	if cfg.UpdateDir != "/data/bin" || cfg.Max != "1.4" || cfg.EnvName("UPDATE_DIR") != "GMCP_UPDATE_DIR" {
		t.Fatalf("cfg = %+v", cfg)
	}
	if !cfg.AllowWrite {
		t.Fatal("env should allow updates")
	}
	explicit := Config{Binary: "gmcp", Version: "0.1.0", UpdateDir: "/flag", Max: "2", Getenv: cfg.Getenv}.resolved()
	if explicit.UpdateDir != "/flag" || explicit.Max != "2" {
		t.Fatalf("explicit values must win: %+v", explicit)
	}
}

func TestAllowWrite(t *testing.T) {
	resolve := func(value string, flag bool) bool {
		return Config{Binary: "tms", AllowWrite: flag, Getenv: func(string) string { return value }}.resolved().AllowWrite
	}
	for _, value := range []string{"", "0", "no"} {
		if resolve(value, false) {
			t.Fatalf("value %q must not allow", value)
		}
	}
	if !resolve("", true) {
		t.Fatal("flag must allow")
	}
	for _, value := range []string{"1", "true", "TRUE", "yes"} {
		if !resolve(value, false) {
			t.Fatalf("value %q must allow", value)
		}
	}
	if name := (Config{Binary: "my-tool"}).EnvName("ALLOW_UPDATE"); name != "MY_TOOL_ALLOW_UPDATE" {
		t.Fatalf("env name = %s", name)
	}
}
