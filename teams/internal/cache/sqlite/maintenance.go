package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	_ "modernc.org/sqlite"

	"github.com/eduvhc/connectors/teams/internal/app"
)

func (s *Store) Status(ctx context.Context) (app.CacheStatus, error) {
	status := app.CacheStatus{Path: s.path}
	counts := []struct {
		table  string
		target *int
	}{
		{"conversations", &status.Conversations},
		{"messages", &status.Messages},
		{"people", &status.People},
	}
	for _, item := range counts {
		if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+item.table).Scan(item.target); err != nil {
			return status, fmt.Errorf("count %s: %w", item.table, err)
		}
	}
	return status, nil
}

func (s *Store) Clear(ctx context.Context, conversationID string) error {
	if s.readOnly {
		return errors.New("cache is read-only")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := clearRows(ctx, tx, conversationID); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.compactAfterCommit(ctx)
}

func (s *Store) compactAfterCommit(ctx context.Context) error {
	if err := s.compact(ctx); err != nil {
		return fmt.Errorf("%w: %v", app.ErrNotCompacted, err)
	}
	return nil
}

func (s *Store) compactFile(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, "VACUUM"); err != nil {
		return err
	}
	var busy, logFrames, checkpointed int
	return s.db.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &logFrames, &checkpointed)
}

func clearRows(ctx context.Context, tx *sql.Tx, conversationID string) error {
	if conversationID == "" {
		for _, statement := range []string{
			"DELETE FROM messages",
			"DELETE FROM sync_state",
			"DELETE FROM conversations",
			"DELETE FROM people",
		} {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	}
	for _, statement := range []string{
		"DELETE FROM messages WHERE conversation_id = ?",
		"DELETE FROM sync_state WHERE conversation_id = ?",
		"DELETE FROM conversations WHERE id = ?",
	} {
		if _, err := tx.ExecContext(ctx, statement, conversationID); err != nil {
			return err
		}
	}
	return nil
}
