package command

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var secretLike = regexp.MustCompile(`(?i)(bearer\s+|token["'=:\s]+|secret["'=:\s]+)[A-Za-z0-9._~+/=-]{8,}|ya29\.[A-Za-z0-9._-]+|1//[A-Za-z0-9._-]{20,}|eyJ[A-Za-z0-9._-]{20,}|basic\s+[A-Za-z0-9+/=]{8,}|(api[_-]?key|passw(or)?d|token|secret)["']?\s*[=:]\s*["']?[^\s"'&,;]+`)

func Redact(text string) string {
	text = strings.TrimSpace(secretLike.ReplaceAllString(text, "[redacted]"))
	if len(text) > maxErrorText {
		cut := maxErrorText
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut] + "…"
	}
	return text
}
