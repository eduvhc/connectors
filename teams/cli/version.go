package cli

import "github.com/eduvhc/connectors/kit/update"

func ResolveVersion(ldflagsVersion string) string {
	return update.ResolveVersion(ldflagsVersion)
}
