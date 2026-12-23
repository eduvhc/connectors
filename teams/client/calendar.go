package client

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/eduvhc/connectors/kit/text"
)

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
	pages, err := newPager(c.session.cfg.GraphBase)
	if err != nil {
		return nil, err
	}
	var events []CalendarEvent
	for target != "" && len(events) < limit {
		if err := pages.visit(target); err != nil {
			return nil, err
		}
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
		if target, err = pages.next(page.NextLink); err != nil {
			return nil, err
		}
	}
	return events, nil
}
