package client

import (
	"context"
	"errors"
	"net/http"
)

func isUnauthorized(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized
}

func (s *Session) dropAudienceToken(ctx context.Context, resource string) error {
	return s.updateToken(ctx, func(doc *TokenDocument) error {
		delete(doc.AudienceTokens, resource)
		return nil
	})
}

func (s *Session) dropSkypeSession(ctx context.Context) error {
	return s.updateToken(ctx, func(doc *TokenDocument) error {
		doc.SkypeSession = nil
		return nil
	})
}

func (s *Session) graphGet(ctx context.Context, target string) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		token, err := s.accessToken(ctx, AudienceGraph)
		if err != nil {
			return nil, err
		}
		body, err := s.getWithRetry(ctx, target, s.cfg.Identity.graphHeaders(token, s.cfg.TimeZone))
		if attempt > 0 || !isUnauthorized(err) {
			return body, err
		}
		if dropErr := s.dropAudienceToken(ctx, AudienceGraph); dropErr != nil {
			return nil, dropErr
		}
	}
}

func (s *Session) chatGet(ctx context.Context, skype *skypeSession, target string) ([]byte, error) {
	body, err := s.getWithRetry(ctx, target, s.cfg.Identity.chatHeaders(skype.SkypeToken))
	if !isUnauthorized(err) {
		return body, err
	}
	if dropErr := s.dropSkypeSession(ctx); dropErr != nil {
		return nil, dropErr
	}
	fresh, sessionErr := s.skypeSession(ctx)
	if sessionErr != nil {
		return nil, sessionErr
	}
	if fresh.ChatBase != skype.ChatBase {
		return nil, err
	}
	*skype = *fresh
	return s.getWithRetry(ctx, target, s.cfg.Identity.chatHeaders(skype.SkypeToken))
}
