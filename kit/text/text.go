package text

import (
	"html"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Cut trims value and keeps at most maxRunes runes, appending an ellipsis after
// the cut; the ellipsis is extra, so the result can be maxRunes+1 runes long.
// A maxRunes of zero or less keeps the whole value.
func Cut(value string, maxRunes int) string {
	value = strings.TrimSpace(value)
	if maxRunes <= 0 || utf8.RuneCountInString(value) <= maxRunes {
		return value
	}
	runes := []rune(value)
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}

// CutBytes returns value cut on a rune boundary to at most maxBytes bytes,
// ending in an ellipsis when maxBytes leaves room for one, and whether it cut.
func CutBytes(value string, maxBytes int) (string, bool) {
	if len(value) <= maxBytes {
		return value, false
	}
	const ellipsis = "…"
	if maxBytes < len(ellipsis) {
		return cutRunes(value, maxBytes), true
	}
	return cutRunes(value, maxBytes-len(ellipsis)) + ellipsis, true
}

func cutRunes(value string, maxBytes int) string {
	var builder strings.Builder
	for _, r := range value {
		if builder.Len()+utf8.RuneLen(r) > max(maxBytes, 0) {
			break
		}
		builder.WriteRune(r)
	}
	return builder.String()
}

var (
	htmlDrop  = regexp.MustCompile(`(?is)<(style|script|head)\b[^>]*>.*?</(style|script|head)>|<blockquote\b[^>]*>.*?</blockquote>|<div class="gmail_quote.*$`)
	htmlBreak = regexp.MustCompile(`(?i)<(br\s*/?|/p|/div|/li|/tr|/h[1-6])>`)
	htmlTag   = regexp.MustCompile(`(?s)<[^>]*>`)
	spaces    = regexp.MustCompile(`[ \t\f\v]+`)
	blankRuns = regexp.MustCompile(`\n{3,}`)
)

func FromHTML(content string) string {
	if content == "" {
		return ""
	}
	value := htmlDrop.ReplaceAllString(content, "\n")
	value = htmlBreak.ReplaceAllString(value, "\n")
	value = htmlTag.ReplaceAllString(value, "")
	value = strings.ReplaceAll(html.UnescapeString(value), "\u00a0", " ")
	var lines []string
	for _, line := range strings.Split(value, "\n") {
		if cleaned := strings.TrimSpace(spaces.ReplaceAllString(line, " ")); cleaned != "" {
			lines = append(lines, cleaned)
		}
	}
	return strings.Join(lines, "\n")
}

var wroteLine = regexp.MustCompile(`(?i)^(on|em|no dia|el|le|am) .{4,200}(wrote|escreveu|escribió|a écrit|schrieb):?\s*$`)

var signatureStarts = []string{
	"-----original message-----",
	"________________________________",
	"sent from my ",
	"enviado do meu ",
	"get outlook for ",
}

func StripQuoted(value string) string {
	value = strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
	var kept []string
	for _, line := range strings.Split(value, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, ">") {
			continue
		}
		if isQuoteStart(trimmed) {
			break
		}
		kept = append(kept, strings.TrimRight(line, " \t"))
	}
	return strings.TrimSpace(blankRuns.ReplaceAllString(strings.Join(kept, "\n"), "\n\n"))
}

func isQuoteStart(line string) bool {
	lower := strings.ToLower(line)
	if lower == "--" || wroteLine.MatchString(line) {
		return true
	}
	for _, start := range signatureStarts {
		if strings.HasPrefix(lower, start) {
			return true
		}
	}
	return false
}
