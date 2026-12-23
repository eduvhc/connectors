package app

import (
	"net/url"
	"strings"
)

const teamsConversationPrefix = "19:"

func ResolveConversationArgument(arg string) string {
	parsed, err := url.Parse(arg)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https" && parsed.Scheme != "msteams") {
		return arg
	}
	for _, segment := range strings.Split(parsed.Path, "/") {
		if decoded, err := url.PathUnescape(segment); err == nil && strings.HasPrefix(decoded, teamsConversationPrefix) {
			return decoded
		}
	}
	return arg
}
