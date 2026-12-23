package client

import (
	"context"
	"time"
)

type PresenceAction struct {
	Heartbeat      *PresenceState
	Preferred      *PresenceState
	ClearPreferred bool
}

type PresencePolicy interface {
	Decide(ctx context.Context, current PresenceStatus, now time.Time) (PresenceAction, error)
}

type PresenceController struct {
	client  *Client
	session *PresenceSession
	policy  PresencePolicy
}

func (c *Client) NewPresenceController(endpointID string, policy PresencePolicy) *PresenceController {
	return &PresenceController{
		client:  c,
		session: c.NewPresenceSession(endpointID),
		policy:  policy,
	}
}

func (c *PresenceController) Session() *PresenceSession {
	return c.session
}

func (c *PresenceController) Step(ctx context.Context, now time.Time) error {
	current, err := c.client.Presence(ctx)
	if err != nil {
		return err
	}
	action, err := c.policy.Decide(ctx, *current, now)
	if err != nil {
		return err
	}
	if action.ClearPreferred {
		if err := c.client.ClearPreferredPresence(ctx); err != nil {
			return err
		}
	}
	if action.Preferred != nil {
		if err := c.client.SetPreferredPresence(ctx, *action.Preferred); err != nil {
			return err
		}
	}
	if action.Heartbeat != nil {
		if err := c.session.Heartbeat(ctx, *action.Heartbeat); err != nil {
			return err
		}
	}
	return nil
}

type StaticPresencePolicy struct {
	State     PresenceState
	Preferred *PresenceState
}

func (p StaticPresencePolicy) Decide(context.Context, PresenceStatus, time.Time) (PresenceAction, error) {
	return PresenceAction{Heartbeat: &p.State, Preferred: p.Preferred}, nil
}
