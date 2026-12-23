package mcp

import (
	"errors"
	"strings"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func SafeError(err error) string {
	var authErr *client.AuthError
	if errors.As(err, &authErr) {
		message := strings.TrimSpace(authErr.Error())
		if message == "" {
			message = "tms is not signed in"
		}
		return message + "; run tms login on the machine that holds the sign-in"
	}
	var apiErr *client.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Error()
	}
	if errors.Is(err, app.ErrCacheNotFound) {
		return "cache not found; run tms sync first"
	}
	return err.Error()
}
