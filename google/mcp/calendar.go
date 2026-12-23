package mcp

import (
	"context"
	"strings"

	"github.com/eduvhc/connectors/google/client"
)

type eventTime struct {
	Date     string `json:"date,omitempty"`
	DateTime string `json:"dateTime,omitempty"`
	TimeZone string `json:"timeZone,omitempty"`
}

type attendee struct {
	Email          string `json:"email"`
	Self           bool   `json:"self,omitempty"`
	ResponseStatus string `json:"responseStatus,omitempty"`
	Organizer      bool   `json:"organizer,omitempty"`
	Optional       bool   `json:"optional,omitempty"`
	DisplayName    string `json:"displayName,omitempty"`
}

type event struct {
	ID          string     `json:"id"`
	Summary     string     `json:"summary"`
	Start       eventTime  `json:"start"`
	End         eventTime  `json:"end"`
	Location    string     `json:"location"`
	HangoutLink string     `json:"hangoutLink"`
	Status      string     `json:"status"`
	Attendees   []attendee `json:"attendees"`
	Organizer   struct {
		Email       string `json:"email"`
		DisplayName string `json:"displayName"`
		Self        bool   `json:"self"`
	} `json:"organizer"`
}

type calendarEntry struct {
	ID       string `json:"id"`
	Summary  string `json:"summary"`
	Primary  bool   `json:"primary"`
	Hidden   bool   `json:"hidden"`
	Selected bool   `json:"selected"`
}

func (t *Tools) calendars(ctx context.Context) ([]calendarEntry, error) {
	var listed struct {
		Items []calendarEntry `json:"items"`
	}
	if err := t.gws.Do(ctx, client.Call{Service: "calendar", Resource: "calendarList", Method: "list",
		Params: map[string]any{"fields": "items(id,summary,primary,hidden,selected)"}}, &listed); err != nil {
		return nil, err
	}
	var kept []calendarEntry
	for _, entry := range listed.Items {
		if entry.Primary || (entry.Selected && !entry.Hidden && !strings.HasSuffix(entry.ID, "#holiday@group.v.calendar.google.com")) {
			kept = append(kept, entry)
		}
	}
	if len(kept) == 0 {
		kept = []calendarEntry{{ID: "primary", Primary: true}}
	}
	return kept, nil
}

func (t *Tools) eventTime(value eventTime) string {
	if value.Date != "" {
		return value.Date
	}
	return t.local(value.DateTime)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
