package client

import (
	"context"
	"fmt"
	"time"
)

func (s *Session) holdPending(doc TokenDocument) {
	s.pendingMu.Lock()
	s.pending = &doc
	s.pendingMu.Unlock()
}

func (s *Session) clearPending() {
	s.pendingMu.Lock()
	s.pending = nil
	s.pendingMu.Unlock()
}

func (s *Session) flushPending() (TokenDocument, bool) {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	if s.pending == nil {
		return TokenDocument{}, false
	}
	if err := s.saveToken(*s.pending); err == nil {
		doc := *s.pending
		s.pending = nil
		return doc, true
	}
	return *s.pending, true
}

func (s *Session) saveRotated(ctx context.Context, doc TokenDocument) {
	var err error
	for attempt := 0; attempt < saveAttempts; attempt++ {
		if err = s.saveToken(doc); err == nil {
			s.clearPending()
			return
		}
		if sleepContext(ctx, time.Duration(attempt+1)*retryBaseDelay/10) != nil {
			break
		}
	}
	s.holdPending(doc)
	fmt.Fprintf(s.cfg.Diagnostics, "tms: warning: could not save the rotated refresh token (%v); using it for this process only: run 'tms login' if this keeps happening\n", err)
}
