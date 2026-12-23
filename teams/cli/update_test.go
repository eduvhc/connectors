package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestProgramNamesTheTeamsRelease(t *testing.T) {
	if Program.Repo != "eduvhc/connectors" || Program.TagPrefix != "teams/v" || Program.Binary != "tms" {
		t.Fatalf("program = %+v", Program)
	}
}

func TestUpdateCommandIsTheSharedOne(t *testing.T) {
	var out, errOut bytes.Buffer
	app := NewApp("0.6.0", &out, &errOut)
	if code := app.Run(context.Background(), []string{"update", "extra"}); code != 2 || !strings.Contains(errOut.String(), "usage: tms update [--check | --rollback] [--json]") {
		t.Fatalf("update extra = %d %q", code, errOut.String())
	}
	if code := app.Run(context.Background(), []string{"help"}); code != 0 || !strings.Contains(out.String(), "update") {
		t.Fatalf("help = %d %q", code, out.String())
	}
}
