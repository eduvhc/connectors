package cli

import "github.com/eduvhc/connectors/teams/internal/app"

func resolveConversationArgument(arg string) string {
	return app.ResolveConversationArgument(arg)
}
