package cli

import "github.com/eduvhc/tms/internal/app"

func resolveConversationArgument(arg string) string {
	return app.ResolveConversationArgument(arg)
}
