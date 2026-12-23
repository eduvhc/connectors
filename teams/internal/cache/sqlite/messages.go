package sqlite

import (
	"context"
	"strings"
	"time"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func (s *Store) UpsertMessages(ctx context.Context, conversationID string, messages []client.Message) error {
	if len(messages) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format(time.RFC3339)
	for _, message := range messages {
		if message.ID == "" {
			continue
		}
		conversation := message.ConversationID
		if conversation == "" {
			conversation = conversationID
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO messages
			(id, conversation_id, root_message_id, sender_mri, sender_name, time_utc,
			 content_html, content_text, content_type, message_type, sequence_id, fetched_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
			 conversation_id=excluded.conversation_id, root_message_id=excluded.root_message_id,
			 sender_mri=excluded.sender_mri, sender_name=excluded.sender_name,
			 time_utc=excluded.time_utc, content_html=excluded.content_html,
			 content_text=excluded.content_text, content_type=excluded.content_type,
			 message_type=excluded.message_type, sequence_id=excluded.sequence_id,
			 fetched_at=excluded.fetched_at`,
			message.ID, conversation, message.RootMessageID, message.Sender, message.SenderName,
			message.Time, message.Content, message.Text, message.ContentType, message.MessageType,
			message.SequenceID, now)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Messages(ctx context.Context, query app.MessageQuery) ([]client.Message, error) {
	limit := query.Limit
	if limit <= 0 {
		limit = defaultQueryLimit
	}
	statement := `SELECT id, conversation_id, root_message_id, sender_mri, sender_name, time_utc,
		content_html, content_text, content_type, message_type, sequence_id FROM messages`
	conditions := []string{}
	args := []any{}
	if query.ConversationID != "" {
		conditions = append(conditions, "conversation_id = ?")
		args = append(args, query.ConversationID)
	}
	if query.ThreadRoot != "" {
		conditions = append(conditions, "root_message_id = ?")
		args = append(args, query.ThreadRoot)
	}
	if query.FromMRI != "" {
		conditions = append(conditions, "sender_mri = ?")
		args = append(args, query.FromMRI)
	}
	if len(conditions) > 0 {
		statement += " WHERE " + strings.Join(conditions, " AND ")
	}
	statement += " ORDER BY time_utc DESC, id DESC LIMIT ?"
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := make([]client.Message, 0)
	for rows.Next() {
		var message client.Message
		if err := rows.Scan(&message.ID, &message.ConversationID, &message.RootMessageID,
			&message.Sender, &message.SenderName, &message.Time, &message.Content, &message.Text,
			&message.ContentType, &message.MessageType, &message.SequenceID); err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for left, right := 0, len(messages)-1; left < right; left, right = left+1, right-1 {
		messages[left], messages[right] = messages[right], messages[left]
	}
	return messages, nil
}
