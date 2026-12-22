package teams

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

const (
	PresenceAvailable = "Available"
	PresenceBusy      = "Busy"
	PresenceAway      = "Away"
	PresenceOffline   = "Offline"

	ActivityAvailable = "Available"
	ActivityBusy      = "Busy"
	ActivityAway      = "Away"
	ActivityOffWork   = "OffWork"
)

type PresenceState struct {
	Availability string `json:"availability"`
	Activity     string `json:"activity,omitempty"`
	DeviceType   string `json:"deviceType,omitempty"`
}

type PresenceOverride struct {
	Availability string `json:"availability,omitempty"`
	Activity     string `json:"activity,omitempty"`
	Expiry       string `json:"expiry,omitempty"`
	PublishTime  string `json:"publishTime,omitempty"`
}

type PresenceStatus struct {
	Availability string            `json:"availability"`
	Activity     string            `json:"activity"`
	DeviceType   string            `json:"deviceType,omitempty"`
	Forced       *PresenceOverride `json:"forced,omitempty"`
	OutOfOffice  bool              `json:"outOfOffice"`
}

type presencePayload struct {
	Availability string `json:"availability"`
	Activity     string `json:"activity"`
	DeviceType   string `json:"deviceType"`
	CalendarData *struct {
		IsOutOfOffice bool `json:"isOutOfOffice"`
	} `json:"calendarData"`
	ForcedAvailability *PresenceOverride `json:"forcedAvailability"`
}

type presenceEndpointRequest struct {
	ID           string `json:"id"`
	Activity     string `json:"activity"`
	Availability string `json:"availability"`
	DeviceType   string `json:"deviceType"`
}

type presenceActivityRequest struct {
	EndpointID string `json:"endpointId"`
	IsActive   bool   `json:"isActive"`
}

type presencePreferredRequest struct {
	Availability string `json:"availability"`
	Activity     string `json:"activity,omitempty"`
}

func presenceIsOutOfOffice(p presencePayload) bool {
	if p.CalendarData != nil && p.CalendarData.IsOutOfOffice {
		return true
	}
	for _, value := range []string{p.Availability, p.Activity} {
		lower := strings.ToLower(value)
		if strings.Contains(lower, "out of office") || strings.Contains(lower, "outofoffice") || strings.Contains(lower, "outofwork") {
			return true
		}
	}
	if p.ForcedAvailability != nil {
		for _, value := range []string{p.ForcedAvailability.Availability, p.ForcedAvailability.Activity} {
			lower := strings.ToLower(value)
			if strings.Contains(lower, "out of office") || strings.Contains(lower, "outofoffice") || strings.Contains(lower, "outofwork") {
				return true
			}
		}
	}
	return false
}

func (s *Session) presenceRequest(ctx context.Context, method, path string, payload any) ([]byte, error) {
	token, err := s.accessToken(ctx, AudiencePresence)
	if err != nil {
		return nil, err
	}
	var body []byte
	if payload != nil {
		if raw, ok := payload.([]byte); ok {
			body = raw
		} else {
			body, err = json.Marshal(payload)
			if err != nil {
				return nil, err
			}
		}
	}
	headers := s.cfg.Identity.baseHeaders()
	headers[headerAuthorization] = "Bearer " + token
	if body != nil {
		headers[headerContentType] = contentTypeJSON
	}
	status, _, response, err := s.request(ctx, method, s.cfg.PresenceBase+path, headers, body)
	if err != nil {
		return nil, err
	}
	if !isSuccess(status) {
		return nil, newAPIError(status, response)
	}
	return response, nil
}

func (c *Client) Presence(ctx context.Context) (*PresenceStatus, error) {
	body, err := c.session.presenceRequest(ctx, http.MethodGet, "/presence", nil)
	if err != nil {
		return nil, err
	}
	var payload presencePayload
	if err := decodeResponse(body, &payload, "presence"); err != nil {
		return nil, err
	}
	return &PresenceStatus{
		Availability: payload.Availability,
		Activity:     payload.Activity,
		DeviceType:   payload.DeviceType,
		Forced:       payload.ForcedAvailability,
		OutOfOffice:  presenceIsOutOfOffice(payload),
	}, nil
}

type PresenceSession struct {
	client     *Client
	EndpointID string
	DeviceType string
}

func (c *Client) NewPresenceSession(endpointID string) *PresenceSession {
	if endpointID == "" {
		endpointID = newUUID()
	}
	return &PresenceSession{client: c, EndpointID: endpointID, DeviceType: "Web"}
}

func (s *PresenceSession) Heartbeat(ctx context.Context, state PresenceState) error {
	if state.Availability == "" {
		return fmt.Errorf("presence availability is required")
	}
	deviceType := state.DeviceType
	if deviceType == "" {
		deviceType = s.DeviceType
	}
	if _, err := s.client.session.presenceRequest(ctx, http.MethodPut, "/endpoints/", presenceEndpointRequest{
		ID:           s.EndpointID,
		Activity:     state.Activity,
		Availability: state.Availability,
		DeviceType:   deviceType,
	}); err != nil {
		return err
	}
	_, err := s.client.session.presenceRequest(ctx, http.MethodPost, "/reportmyactivity/", presenceActivityRequest{
		EndpointID: s.EndpointID,
		IsActive:   true,
	})
	return err
}

func (c *Client) SetPreferredPresence(ctx context.Context, state PresenceState) error {
	if state.Availability == "" {
		return fmt.Errorf("presence availability is required")
	}
	activity := state.Activity
	if activity == "" && state.Availability == PresenceOffline {
		activity = ActivityOffWork
	}
	_, err := c.session.presenceRequest(ctx, http.MethodPut, "/forceavailability/", presencePreferredRequest{
		Availability: state.Availability,
		Activity:     activity,
	})
	return err
}

func (c *Client) ClearPreferredPresence(ctx context.Context) error {
	_, err := c.session.presenceRequest(ctx, http.MethodPut, "/forceavailability/", []byte{})
	return err
}
