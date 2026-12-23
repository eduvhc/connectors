package client

import (
	"context"
	"encoding/json"
	"net/http"
)

func (s *Session) presenceRequest(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	token, err := s.accessToken(ctx, AudiencePresence)
	if err != nil {
		return nil, err
	}
	headers := s.cfg.Identity.authorizedHeaders(token)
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
	body, err := c.session.presenceRequest(ctx, http.MethodGet, presencePath, nil)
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
	return &PresenceSession{client: c, EndpointID: endpointID, DeviceType: presenceDeviceWeb}
}

func (s *PresenceSession) Heartbeat(ctx context.Context, state PresenceState) error {
	if state.Availability == "" {
		return errPresenceAvailabilityRequired
	}
	deviceType := state.DeviceType
	if deviceType == "" {
		deviceType = s.DeviceType
	}
	endpointBody, err := json.Marshal(presenceEndpointRequest{
		ID:           s.EndpointID,
		Activity:     state.Activity,
		Availability: state.Availability,
		DeviceType:   deviceType,
	})
	if err != nil {
		return err
	}
	if _, err := s.client.session.presenceRequest(ctx, http.MethodPut, presenceEndpointsPath, endpointBody); err != nil {
		return err
	}
	activityBody, err := json.Marshal(presenceActivityRequest{EndpointID: s.EndpointID, IsActive: true})
	if err != nil {
		return err
	}
	_, err = s.client.session.presenceRequest(ctx, http.MethodPost, presenceReportActivityPath, activityBody)
	return err
}

func (c *Client) SetPreferredPresence(ctx context.Context, state PresenceState) error {
	if state.Availability == "" {
		return errPresenceAvailabilityRequired
	}
	activity := state.Activity
	if activity == "" && state.Availability == PresenceOffline {
		activity = ActivityOffWork
	}
	body, err := json.Marshal(presencePreferredRequest{Availability: state.Availability, Activity: activity})
	if err != nil {
		return err
	}
	_, err = c.session.presenceRequest(ctx, http.MethodPut, presenceForceAvailabilityPath, body)
	return err
}

func (c *Client) ClearPreferredPresence(ctx context.Context) error {
	_, err := c.session.presenceRequest(ctx, http.MethodPut, presenceForceAvailabilityPath, []byte{})
	return err
}
