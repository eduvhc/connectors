package mcp

import (
	"context"
	"strings"
)

type channelsInput struct {
	Filter string `json:"filter,omitempty" jsonschema:"part of the team or channel name"`
}

type channelItem struct {
	ID             string `json:"id"`
	Team           string `json:"team,omitempty"`
	Name           string `json:"name"`
	MembershipType string `json:"membershipType,omitempty"`
}

type channelsOutput struct {
	Channels  []channelItem `json:"channels"`
	Truncated bool          `json:"truncated,omitempty"`
	Hint      string        `json:"hint,omitempty"`
}

func (t *toolset) channels(ctx context.Context, input channelsInput) (channelsOutput, error) {
	channels, err := t.backend(t.config()).Channels(ctx)
	if err != nil {
		return channelsOutput{}, err
	}
	filter := strings.ToLower(strings.TrimSpace(input.Filter))
	items := make([]channelItem, 0, len(channels))
	for _, channel := range channels {
		if filter != "" && !strings.Contains(strings.ToLower(channel.TeamName+" "+channel.DisplayName), filter) {
			continue
		}
		items = append(items, channelItem{
			ID:             channel.ID,
			Team:           channel.TeamName,
			Name:           channel.DisplayName,
			MembershipType: channel.MembershipType,
		})
	}
	return fitResult(items, func(items []channelItem, truncated bool, hint string) channelsOutput {
		if items == nil {
			items = make([]channelItem, 0)
		}
		return channelsOutput{Channels: items, Truncated: truncated, Hint: hint}
	}, false, "", "add a filter or narrow the name", false), nil
}
