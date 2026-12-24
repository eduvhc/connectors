package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

type HTTPServer struct {
	address string
	handler http.Handler
}

func (s *Server) Prepare(options HTTPOptions) (*HTTPServer, error) {
	address := strings.TrimSpace(options.Addr)
	if address == "" {
		address = defaultHTTPAddr
	}
	if strings.HasPrefix(address, ":") {
		address = "127.0.0.1" + address
	}
	if !options.AllowNonLoopback && !loopbackAddress(address) {
		return nil, fmt.Errorf("refusing to listen on %q: it is not a loopback address; set AllowNonLoopback to serve beyond this machine", address)
	}
	handler, err := s.HTTPHandler(options)
	if err != nil {
		return nil, err
	}
	return &HTTPServer{address: address, handler: handler}, nil
}

func (s *Server) ServeHTTP(ctx context.Context, options HTTPOptions) error {
	prepared, err := s.Prepare(options)
	if err != nil {
		return err
	}
	return prepared.Serve(ctx)
}

func (h *HTTPServer) Serve(ctx context.Context) error {
	listener, err := net.Listen("tcp", h.address)
	if err != nil {
		return err
	}
	server := &http.Server{
		Handler:           h.handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    maxHeaderBytes,
	}
	result := make(chan error, 1)
	go func() {
		result <- server.Serve(listener)
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		shutdownErr := server.Shutdown(shutdownCtx)
		serveErr := <-result
		if errors.Is(serveErr, http.ErrServerClosed) {
			serveErr = nil
		}
		if shutdownErr != nil {
			return shutdownErr
		}
		return serveErr
	case serveErr := <-result:
		if errors.Is(serveErr, http.ErrServerClosed) {
			return nil
		}
		return serveErr
	}
}
