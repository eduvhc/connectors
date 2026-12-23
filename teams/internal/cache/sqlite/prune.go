package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/eduvhc/connectors/teams/internal/app"
)

func (s *Store) Prune(ctx context.Context, before time.Time) (app.PruneReport, error) {
	var report app.PruneReport
	if s.readOnly {
		return report, errors.New("cache is read-only")
	}
	cutoff := before.UTC().Format(time.RFC3339)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return report, err
	}
	defer tx.Rollback()
	steps := []struct {
		target    *int
		statement string
	}{
		{&report.Messages, `DELETE FROM messages WHERE time_utc <> '' AND time_utc < ?`},
		{nil, `DELETE FROM sync_state WHERE conversation_id IN (` + staleConversations + `)`},
		{&report.Conversations, `DELETE FROM conversations WHERE id IN (` + staleConversations + `)`},
		{&report.People, `DELETE FROM people WHERE updated_at < ? AND mri NOT IN (SELECT sender_mri FROM messages)`},
	}
	for _, step := range steps {
		count, err := execCount(ctx, tx, step.statement, cutoff)
		if err != nil {
			return report, err
		}
		if step.target != nil {
			*step.target = count
		}
	}
	if err := tx.Commit(); err != nil {
		return report, err
	}
	if report.Messages+report.Conversations+report.People == 0 {
		return report, nil
	}
	return report, s.compactAfterCommit(ctx)
}

const staleConversations = `SELECT id FROM conversations WHERE last_message_time <> '' AND last_message_time < ?1
	AND id NOT IN (SELECT conversation_id FROM messages)`

func execCount(ctx context.Context, tx *sql.Tx, statement, cutoff string) (int, error) {
	result, err := tx.ExecContext(ctx, statement, cutoff)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	return int(count), err
}
