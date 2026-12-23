package client

import (
	"context"
	"net/url"
	"slices"
	"strings"
)

type graphPage[T any] struct {
	Value    []T    `json:"value"`
	NextLink string `json:"@odata.nextLink"`
}

func (c *Client) Teams(ctx context.Context) ([]Team, error) {
	var teams []Team
	pages, err := newPager(c.session.cfg.GraphBase)
	if err != nil {
		return nil, err
	}
	target := c.session.cfg.GraphBase + "/me/joinedTeams?" + querySelect + "=" + graphTeamsSelect
	for target != "" {
		if err := pages.visit(target); err != nil {
			return nil, err
		}
		body, err := c.session.graphGet(ctx, target)
		if err != nil {
			return nil, err
		}
		var page graphPage[Team]
		if err := decodeResponse(body, &page, "teams"); err != nil {
			return nil, err
		}
		teams = append(teams, page.Value...)
		if target, err = pages.next(page.NextLink); err != nil {
			return nil, err
		}
	}
	slices.SortFunc(teams, func(a, b Team) int {
		return strings.Compare(strings.ToLower(a.DisplayName), strings.ToLower(b.DisplayName))
	})
	return teams, nil
}

func (c *Client) Channels(ctx context.Context) ([]Channel, error) {
	teams, err := c.Teams(ctx)
	if err != nil {
		return nil, err
	}
	var channels []Channel
	for _, team := range teams {
		pages, err := newPager(c.session.cfg.GraphBase)
		if err != nil {
			return nil, err
		}
		target := c.session.cfg.GraphBase + "/teams/" + url.PathEscape(team.ID) + "/channels?" + querySelect + "=" + graphChannelsSelect
		for target != "" {
			if err := pages.visit(target); err != nil {
				return nil, err
			}
			body, err := c.session.graphGet(ctx, target)
			if err != nil {
				return nil, err
			}
			var page graphPage[Channel]
			if err := decodeResponse(body, &page, "channels"); err != nil {
				return nil, err
			}
			for _, channel := range page.Value {
				channel.TeamID = team.ID
				channel.TeamName = team.DisplayName
				channels = append(channels, channel)
			}
			if target, err = pages.next(page.NextLink); err != nil {
				return nil, err
			}
		}
	}
	slices.SortFunc(channels, func(a, b Channel) int {
		return strings.Compare(
			strings.ToLower(a.TeamName+"\x00"+a.DisplayName),
			strings.ToLower(b.TeamName+"\x00"+b.DisplayName),
		)
	})
	return channels, nil
}
