package mcpserver

import (
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
)

func loopbackAddress(address string) bool {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) loadBearerToken(options HTTPOptions) (string, error) {
	token, err := s.readBearerToken(options.TokenEnv, options.TokenFileEnv)
	if err != nil {
		return "", err
	}
	minimum := options.MinTokenLength
	if minimum <= 0 {
		minimum = defaultMinTokenBytes
	}
	if len(token) < minimum {
		return "", fmt.Errorf("the bearer token is shorter than %d bytes", minimum)
	}
	return token, nil
}

func (s *Server) readBearerToken(tokenEnv, tokenFileEnv string) (string, error) {
	if strings.TrimSpace(tokenEnv) == "" {
		return "", errors.New("HTTP mode requires a token environment variable")
	}
	if value := strings.TrimSpace(os.Getenv(tokenEnv)); value != "" {
		return value, nil
	}
	if strings.TrimSpace(tokenFileEnv) != "" {
		if path := strings.TrimSpace(os.Getenv(tokenFileEnv)); path != "" {
			data, err := os.ReadFile(path)
			if err != nil {
				return "", fmt.Errorf("read bearer token from %s: %w", tokenFileEnv, err)
			}
			if info, err := os.Stat(path); err == nil && info.Mode().Perm()&0o077 != 0 {
				s.logger().Warn("bearer token file is readable by group or others", "path", path, "mode", info.Mode().Perm().String())
			}
			if value := strings.TrimSpace(string(data)); value != "" {
				return value, nil
			}
		}
	}
	if strings.TrimSpace(tokenFileEnv) != "" {
		return "", fmt.Errorf("HTTP mode requires %s or %s", tokenEnv, tokenFileEnv)
	}
	return "", fmt.Errorf("HTTP mode requires %s", tokenEnv)
}
