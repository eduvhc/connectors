package client

import (
	"encoding/json"
	"fmt"
	"net/http"
)

type AuthError struct {
	Reason    string
	Permanent bool
}

func (e *AuthError) Error() string {
	return e.Reason
}

type APIError struct {
	Status  int
	Body    string
	Payload map[string]any
}

func (e *APIError) Error() string {
	if e.Status == 0 {
		return "request failed: " + e.Body
	}
	if code, _ := e.Payload["error"].(string); code != "" {
		return fmt.Sprintf("HTTP %d: %s", e.Status, code)
	}
	if outer, ok := e.Payload["error"].(map[string]any); ok {
		if code, _ := outer["code"].(string); code != "" {
			return fmt.Sprintf("HTTP %d: %s", e.Status, code)
		}
	}
	return fmt.Sprintf("HTTP %d", e.Status)
}

func newAPIError(status int, body []byte) *APIError {
	var payload map[string]any
	if json.Unmarshal(body, &payload) != nil {
		payload = nil
	}
	return &APIError{Status: status, Body: string(body), Payload: payload}
}

func isSuccess(status int) bool {
	return status >= http.StatusOK && status < http.StatusMultipleChoices
}
