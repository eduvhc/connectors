package client

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/eduvhc/connectors/kit/text"
)

type graphPage[T any] struct {
	Value    []T    `json:"value"`
	NextLink string `json:"@odata.nextLink"`
}

func (c *Client) Teams(ctx context.Context) ([]Team, error) {
	var teams []Team
	target := c.session.cfg.GraphBase + "/me/joinedTeams?" + querySelect + "=" + graphTeamsSelect
	for target != "" {
		body, err := c.session.graphGet(ctx, target)
		if err != nil {
			return nil, err
		}
		var page graphPage[Team]
		if err := decodeResponse(body, &page, "teams"); err != nil {
			return nil, err
		}
		teams = append(teams, page.Value...)
		target = page.NextLink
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
		target := c.session.cfg.GraphBase + "/teams/" + url.PathEscape(team.ID) + "/channels?" + querySelect + "=" + graphChannelsSelect
		for target != "" {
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
			target = page.NextLink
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

type graphEvent struct {
	ID        string    `json:"id"`
	Subject   string    `json:"subject"`
	Start     TimePoint `json:"start"`
	End       TimePoint `json:"end"`
	Organizer struct {
		EmailAddress Organizer `json:"emailAddress"`
	} `json:"organizer"`
	Location struct {
		DisplayName string `json:"displayName"`
	} `json:"location"`
	OnlineMeeting *struct {
		JoinURL string `json:"joinUrl"`
	} `json:"onlineMeeting"`
	IsAllDay       bool   `json:"isAllDay"`
	ShowAs         string `json:"showAs"`
	ResponseStatus struct {
		Response string `json:"response"`
	} `json:"responseStatus"`
	WebLink     string `json:"webLink"`
	BodyPreview string `json:"bodyPreview"`
	Body        struct {
		Content string `json:"content"`
	} `json:"body"`
}

func (c *Client) Calendar(ctx context.Context, options CalendarOptions) ([]CalendarEvent, error) {
	from := options.From
	if from.IsZero() {
		from = c.session.cfg.Now()
	}
	until := options.Until
	if until.IsZero() {
		until = from.AddDate(0, 0, DefaultCalendarDays)
	}
	if !until.After(from) {
		return nil, fmt.Errorf("calendar end must be after start")
	}
	limit := clampLimit(options.Limit, DefaultCalendarLimit)
	query := url.Values{}
	query.Set(queryStartDateTime, from.UTC().Format(graphDateTimeFormat))
	query.Set(queryEndDateTime, until.UTC().Format(graphDateTimeFormat))
	selectFields := graphCalendarSelect
	if options.IncludeBody {
		selectFields = graphCalendarSelectBody
	}
	query.Set(querySelect, selectFields)
	query.Set(queryOrderBy, graphCalendarOrder)
	query.Set(queryTop, strconv.Itoa(min(limit, calendarPageSize)))
	target := c.session.cfg.GraphBase + "/me/calendarView?" + query.Encode()
	var events []CalendarEvent
	for target != "" && len(events) < limit {
		body, err := c.session.graphGet(ctx, target)
		if err != nil {
			return nil, err
		}
		var page graphPage[graphEvent]
		if err := decodeResponse(body, &page, "calendar"); err != nil {
			return nil, err
		}
		for _, event := range page.Value {
			converted := CalendarEvent{
				ID:          event.ID,
				Subject:     event.Subject,
				Start:       event.Start,
				End:         event.End,
				Organizer:   event.Organizer.EmailAddress,
				Location:    event.Location.DisplayName,
				IsAllDay:    event.IsAllDay,
				ShowAs:      event.ShowAs,
				Response:    event.ResponseStatus.Response,
				WebLink:     event.WebLink,
				BodyPreview: text.FromHTML(event.BodyPreview),
			}
			if options.IncludeBody {
				converted.Body = text.FromHTML(event.Body.Content)
			}
			if event.OnlineMeeting != nil && event.OnlineMeeting.JoinURL != "" {
				converted.Online = true
				converted.JoinURL = event.OnlineMeeting.JoinURL
			}
			events = append(events, converted)
			if len(events) >= limit {
				break
			}
		}
		target = page.NextLink
	}
	return events, nil
}
