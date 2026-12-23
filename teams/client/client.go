package client

import (
	"context"
	"errors"
	"io"
)

type Client struct {
	session *Session
}

func NewClient(cfg Config) *Client {
	return &Client{session: NewSession(cfg)}
}

func (c *Client) Session() *Session {
	return c.session
}

func (c *Client) Login(ctx context.Context, output io.Writer) error {
	return c.session.Login(ctx, output)
}

type AudienceStatus struct {
	Resource string `json:"resource"`
	OK       bool   `json:"ok"`
	Error    string `json:"error,omitempty"`
}

type AuthStatus struct {
	SignedIn            bool             `json:"signedIn"`
	User                string           `json:"user,omitempty"`
	NeedsLogin          bool             `json:"needsLogin"`
	RenewsAutomatically bool             `json:"renewsAutomatically"`
	Audiences           []AudienceStatus `json:"audiences"`
	AuthzOK             bool             `json:"authzOk"`
	Region              string           `json:"region,omitempty"`
	ChatService         string           `json:"chatService,omitempty"`
	AuthzError          string           `json:"authzError,omitempty"`
}

func isAuthFailure(err error) bool {
	var authErr *AuthError
	return errors.As(err, &authErr)
}

func (c *Client) AuthStatus(ctx context.Context) AuthStatus {
	doc, err := c.session.loadToken(ctx)
	if err != nil {
		return AuthStatus{NeedsLogin: isAuthFailure(err), AuthzError: err.Error(), Audiences: []AudienceStatus{}}
	}
	status := AuthStatus{SignedIn: doc.RefreshToken != "", User: doc.User, NeedsLogin: doc.RefreshToken == ""}
	for _, resource := range []string{AudienceSpaces, AudienceGraph} {
		check := AudienceStatus{Resource: resource}
		if _, err := c.session.accessToken(ctx, resource); err != nil {
			check.Error = err.Error()
			status.NeedsLogin = status.NeedsLogin || isAuthFailure(err)
		} else {
			check.OK = true
		}
		status.Audiences = append(status.Audiences, check)
	}
	if !status.SignedIn {
		return status
	}
	skype, err := c.session.skypeSession(ctx)
	if err != nil {
		status.AuthzError = err.Error()
		status.NeedsLogin = status.NeedsLogin || isAuthFailure(err)
		return status
	}
	status.AuthzOK = true
	status.Region = skype.Region
	status.ChatService = skype.ChatBase
	status.RenewsAutomatically = !status.NeedsLogin
	return status
}
