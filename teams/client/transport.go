package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	mathrand "math/rand/v2"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (s *Session) client() *http.Client {
	return s.httpClient
}

func (s *Session) pace(ctx context.Context) error {
	delay := s.cfg.RequestDelay
	if s.cfg.RequestJitter > 0 {
		delay += time.Duration(mathrand.Int64N(int64(s.cfg.RequestJitter) + 1))
	}
	if delay <= 0 {
		return nil
	}
	return sleepContext(ctx, delay)
}

func (s *Session) logRequest(req *http.Request) {
	if !s.cfg.DebugHTTP {
		return
	}
	headers := req.Header.Clone()
	for _, name := range []string{headerAuthorization, headerAuthentication, headerCookie} {
		if headers.Get(name) != "" {
			headers.Set(name, "<redacted>")
		}
	}
	keys := make([]string, 0, len(headers))
	for key := range headers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+headers.Get(key))
	}
	fmt.Fprintf(s.cfg.Diagnostics, "teams http %s %s %s\n", req.Method, req.URL.Redacted(), strings.Join(parts, " "))
}

func (s *Session) prepareRequest(ctx context.Context, method, target string, headers map[string]string, body []byte) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, err
	}
	for key, value := range s.cfg.Identity.baseHeaders() {
		req.Header.Set(key, value)
	}
	if req.Header.Get(headerCorrelationID) == "" {
		if correlation := newUUID(); correlation != "" {
			req.Header.Set(headerCorrelationID, correlation)
		}
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	return req, nil
}

func (s *Session) request(ctx context.Context, method, target string, headers map[string]string, body []byte) (status int, responseHeader http.Header, data []byte, err error) {
	if err := s.pace(ctx); err != nil {
		return 0, nil, nil, err
	}
	req, err := s.prepareRequest(ctx, method, target, headers, body)
	if err != nil {
		return 0, nil, nil, err
	}
	s.logRequest(req)
	started := time.Now()
	requestCtx, spanInfo := s.telemetry.startRequest(ctx, method, target)
	defer func() {
		s.telemetry.finishRequest(requestCtx, spanInfo, status, err, time.Since(started))
	}()
	response, err := s.client().Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, nil, nil, ctxErr
		}
		return 0, nil, nil, &APIError{Status: 0, Body: transportReason(err)}
	}
	defer response.Body.Close()
	data, err = io.ReadAll(io.LimitReader(response.Body, s.cfg.MaxResponseBytes+1))
	if err == nil && int64(len(data)) > s.cfg.MaxResponseBytes {
		return response.StatusCode, response.Header, nil, fmt.Errorf("response too large: more than %d bytes", s.cfg.MaxResponseBytes)
	}
	return response.StatusCode, response.Header, data, err
}

func transportReason(err error) string {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		host := ""
		if parsed, parseErr := url.Parse(urlErr.URL); parseErr == nil {
			host = parsed.Host
		}
		return strings.TrimSpace(urlErr.Op + " " + host + ": " + urlErr.Err.Error())
	}
	return err.Error()
}

func (s *Session) sleep(ctx context.Context, delay time.Duration) error {
	if s.cfg.Sleep != nil {
		s.cfg.Sleep(delay)
		return ctx.Err()
	}
	return sleepContext(ctx, delay)
}

func (s *Session) getWithRetry(ctx context.Context, target string, headers map[string]string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < maxRequestAttempts; attempt++ {
		status, responseHeaders, body, err := s.request(ctx, http.MethodGet, target, headers, nil)
		if err == nil && status >= 200 && status < 300 {
			return body, nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = newAPIError(status, body)
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if attempt == maxRequestAttempts-1 || !isRetryable(lastErr) {
			return nil, lastErr
		}
		if err := s.sleep(ctx, retryDelay(responseHeaders.Get(headerRetryAfter), attempt)); err != nil {
			return nil, err
		}
	}
	return nil, lastErr
}

func isRetryable(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Status == 0 || apiErr.Status == http.StatusTooManyRequests || apiErr.Status >= 500
	}
	return false
}

func retryDelay(header string, attempt int) time.Duration {
	if header != "" {
		if seconds, err := strconv.Atoi(header); err == nil && seconds >= 0 {
			return min(time.Duration(seconds)*time.Second, maxRetryAfter)
		}
		if parsed, err := http.ParseTime(header); err == nil {
			if delay := time.Until(parsed); delay > 0 && delay <= maxRetryAfter {
				return delay
			}
		}
	}
	return time.Duration(attempt+1) * retryBaseDelay
}
