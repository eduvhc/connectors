package main

import (
	"encoding/json"
	"flag"
	"fmt"
)

const (
	jsonFlag      = "json"
	countFlag     = "n"
	threadFlag    = "thread"
	fromFlag      = "from"
	daysFlag      = "days"
	limitFlag     = "limit"
	timezoneFlag  = "timezone"
	statusCommand = "status"
	readFailedFmt = "Teams read failed: %v"
)

func newFlags(name string) (*flag.FlagSet, *bool) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs, fs.Bool(jsonFlag, false, "print JSON")
}

func writeJSON(value any) {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, readFailedFmt+"\n", err)
		return
	}
	fmt.Fprintln(stdout, string(encoded))
}

func readError(err error) int {
	fmt.Fprintf(stderr, readFailedFmt+"\n", err)
	return 1
}

func statusArgs(args []string, usageLine string) ([]string, bool) {
	if len(args) == 0 {
		return args, true
	}
	if args[0] != statusCommand {
		fmt.Fprintln(stderr, usageLine)
		return nil, false
	}
	return args[1:], true
}
