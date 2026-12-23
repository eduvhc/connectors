package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	RetentionEnv         = "TMS_CACHE_RETENTION_DAYS"
	DefaultRetentionDays = 90
	day                  = 24 * time.Hour
)

func RetentionFromEnv() (time.Duration, error) {
	value := strings.TrimSpace(os.Getenv(RetentionEnv))
	if value == "" {
		return DefaultRetentionDays * day, nil
	}
	days, err := strconv.Atoi(value)
	if err != nil || days < 0 {
		return 0, fmt.Errorf("%s must be a number of days, 0 or more (got %q)", RetentionEnv, value)
	}
	return time.Duration(days) * day, nil
}

func (s *Service) Prune(ctx context.Context, retention time.Duration) (PruneReport, error) {
	if retention <= 0 {
		return PruneReport{}, errors.New("retention must be at least one day")
	}
	return s.store.Prune(ctx, s.now().Add(-retention))
}

func (s *Service) pruneAfterSync(ctx context.Context, report *SyncReport, retention time.Duration) {
	if retention <= 0 {
		return
	}
	pruned, err := s.Prune(ctx, retention)
	if err != nil {
		report.Warnings = append(report.Warnings, "prune: "+err.Error())
	}
	if pruned != (PruneReport{}) {
		report.Pruned = &pruned
	}
}
