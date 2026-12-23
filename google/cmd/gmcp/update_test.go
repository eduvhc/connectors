package main

import (
	"errors"
	"testing"
)

func TestProgramNamesTheGoogleRelease(t *testing.T) {
	if program.Repo != "eduvhc/connectors" || program.TagPrefix != "google/v" || program.Binary != "gmcp" {
		t.Fatalf("program = %+v", program)
	}
}

func TestUpdateSubcommandKeepsItsExitCode(t *testing.T) {
	var code errExit
	if err := run([]string{"update", "extra"}, "0.2.0"); !errors.As(err, &code) || code != 2 {
		t.Fatalf("update extra = %v", err)
	}
	if err := run([]string{"version"}, "0.2.0"); err != nil {
		t.Fatal(err)
	}
}
