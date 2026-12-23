package mcp

import (
	"context"

	"github.com/eduvhc/connectors/kit/mcpserver"
	"github.com/eduvhc/connectors/teams/client"
)

type presenceOutput struct {
	Availability string                   `json:"availability"`
	Activity     string                   `json:"activity"`
	DeviceType   string                   `json:"deviceType,omitempty"`
	Forced       *client.PresenceOverride `json:"forced,omitempty"`
	OutOfOffice  bool                     `json:"outOfOffice"`
}

func (t *toolset) presence(ctx context.Context, _ noInput) (presenceOutput, error) {
	status, err := t.backend(t.config()).Presence(ctx)
	if err != nil {
		return presenceOutput{}, err
	}
	if status == nil {
		return presenceOutput{}, mcpserver.Faultf("presence is unavailable")
	}
	return presenceOutput{
		Availability: status.Availability,
		Activity:     status.Activity,
		DeviceType:   status.DeviceType,
		Forced:       status.Forced,
		OutOfOffice:  status.OutOfOffice,
	}, nil
}
