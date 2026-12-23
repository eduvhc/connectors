package cli

import (
	"encoding/json"
	"flag"
	"fmt"
)

const (
	jsonFlag         = "json"
	countFlag        = "n"
	threadFlag       = "thread"
	fromFlag         = "from"
	daysFlag         = "days"
	limitFlag        = "limit"
	timezoneFlag     = "timezone"
	scanLimitFlag    = "scan-limit"
	cachedFlag       = "cached"
	conversationFlag = "conversation"
	messagesFlag     = "messages"
	checkFlag        = "check"
	statusCommand    = "status"
	readFailedFmt    = "tms read failed: %v"
)

func (a *App) newFlags(name string) (*flag.FlagSet, *bool) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(a.err)
	return fs, fs.Bool(jsonFlag, false, "print JSON")
}

func (a *App) writeJSON(value any) {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fmt.Fprintf(a.err, readFailedFmt+"\n", err)
		return
	}
	fmt.Fprintln(a.out, string(encoded))
}

func (a *App) readError(err error) int {
	fmt.Fprintf(a.err, readFailedFmt+"\n", err)
	return 1
}

func (a *App) statusArgs(args []string, usageLine string) ([]string, bool) {
	if len(args) == 0 {
		return args, true
	}
	if args[0] != statusCommand {
		fmt.Fprintln(a.err, usageLine)
		return nil, false
	}
	return args[1:], true
}
