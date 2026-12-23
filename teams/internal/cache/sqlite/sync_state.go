package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/eduvhc/connectors/teams/internal/app"
)

func (s *Store) SyncState(ctx context.Context, conversationID string) (app.SyncState, error) {
	state := app.SyncState{ConversationID: conversationID}
	row := s.db.QueryRowContext(ctx, `SELECT newest_message_id, last_sync_at, last_error
		FROM sync_state WHERE conversation_id = ?`, conversationID)
	err := row.Scan(&state.NewestMessageID, &state.LastSyncAt, &state.LastError)
	if errors.Is(err, sql.ErrNoRows) {
		return state, nil
	}
	return state, err
}

func (s *Store) SaveSyncState(ctx context.Context, state app.SyncState) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO sync_state
		(conversation_id, newest_message_id, last_sync_at, last_error) VALUES (?, ?, ?, ?)
		ON CONFLICT(conversation_id) DO UPDATE SET
		 newest_message_id=excluded.newest_message_id, last_sync_at=excluded.last_sync_at,
		 last_error=excluded.last_error`,
		state.ConversationID, state.NewestMessageID, state.LastSyncAt, state.LastError)
	return err
}
