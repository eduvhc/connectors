package mcpserver

import (
	"errors"
	"fmt"
	"log/slog"
)

const genericErrorText = "internal error; see server logs"

type Fault struct {
	Message string
}

func (f Fault) Error() string {
	return f.Message
}

func Faultf(format string, args ...any) error {
	return Fault{Message: fmt.Sprintf(format, args...)}
}

func (s *Server) safeError(tool string, err error) string {
	var fault Fault
	if errors.As(err, &fault) {
		return fault.Message
	}
	s.logger().Error("tool failed", "tool", tool, "error", err)
	if s.options.ErrorText != nil {
		return s.options.ErrorText(err)
	}
	return genericErrorText
}

func (s *Server) logger() *slog.Logger {
	if s.options.Logger != nil {
		return s.options.Logger
	}
	return slog.Default()
}
