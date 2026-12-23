package update

import "testing"

func TestConfigReadsEnvironment(t *testing.T) {
	env := map[string]string{"GMCP_UPDATE_DIR": " /data/bin ", "GMCP_UPDATE_MAX": "1.4", "GMCP_ALLOW_UPDATE": "1"}
	cfg := Config{Binary: "gmcp", Version: "0.1.0", Getenv: func(name string) string { return env[name] }}.resolved()
	if cfg.UpdateDir != "/data/bin" || cfg.Max != "1.4" || cfg.EnvName("UPDATE_DIR") != "GMCP_UPDATE_DIR" {
		t.Fatalf("cfg = %+v", cfg)
	}
	if !Allowed(cfg, false) {
		t.Fatal("env should allow updates")
	}
	explicit := Config{Binary: "gmcp", Version: "0.1.0", UpdateDir: "/flag", Max: "2", Getenv: cfg.Getenv}.resolved()
	if explicit.UpdateDir != "/flag" || explicit.Max != "2" {
		t.Fatalf("explicit values must win: %+v", explicit)
	}
}

func TestAllowed(t *testing.T) {
	withValue := func(value string) Config {
		return Config{Binary: "tms", Getenv: func(string) string { return value }}
	}
	for _, value := range []string{"", "0", "no"} {
		if Allowed(withValue(value), false) {
			t.Fatalf("value %q must not allow", value)
		}
	}
	if !Allowed(withValue(""), true) {
		t.Fatal("flag must allow")
	}
	for _, value := range []string{"1", "true", "TRUE", "yes"} {
		if !Allowed(withValue(value), false) {
			t.Fatalf("value %q must allow", value)
		}
	}
	if name := (Config{Binary: "my-tool"}).EnvName("ALLOW_UPDATE"); name != "MY_TOOL_ALLOW_UPDATE" {
		t.Fatalf("env name = %s", name)
	}
}
