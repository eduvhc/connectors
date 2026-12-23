package sqlite

import (
	"context"
	"encoding/json"
	"time"

	"github.com/eduvhc/connectors/teams/client"
	"github.com/eduvhc/connectors/teams/internal/app"
)

func (s *Store) UpsertConversations(ctx context.Context, conversations []client.Conversation) error {
	if len(conversations) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UTC().Format(time.RFC3339)
	for _, conversation := range conversations {
		if conversation.ID == "" {
			continue
		}
		members, err := json.Marshal(conversation.Members)
		if err != nil {
			return err
		}
		var preview client.MessagePreview
		if conversation.LastMessage != nil {
			preview = *conversation.LastMessage
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO conversations
			(id, kind, topic, thread_type, members_json, last_message_id,
			 last_message_sender, last_message_sender_name, last_message_text,
			 last_message_content, last_message_time, last_message_type, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
			 kind=excluded.kind, topic=excluded.topic, thread_type=excluded.thread_type,
			 members_json=excluded.members_json, last_message_id=excluded.last_message_id,
			 last_message_sender=excluded.last_message_sender,
			 last_message_sender_name=excluded.last_message_sender_name,
			 last_message_text=excluded.last_message_text,
			 last_message_content=excluded.last_message_content,
			 last_message_time=excluded.last_message_time,
			 last_message_type=excluded.last_message_type,
			 updated_at=excluded.updated_at`,
			conversation.ID, conversation.Kind, conversation.Topic, conversation.ThreadType,
			string(members), preview.ID, preview.Sender, preview.SenderName, preview.Text,
			preview.Content, preview.Time, preview.MessageType, now)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Conversations(ctx context.Context, query app.ConversationQuery) ([]client.Conversation, error) {
	limit := query.Limit
	if limit <= 0 {
		limit = defaultQueryLimit
	}
	statement := `SELECT id, kind, topic, thread_type, members_json,
		last_message_id, last_message_sender, last_message_sender_name, last_message_text,
		last_message_content, last_message_time, last_message_type
		FROM conversations`
	args := []any{}
	if query.Kind != "" {
		statement += " WHERE kind = ?"
		args = append(args, query.Kind)
	}
	statement += " ORDER BY last_message_time DESC, id ASC LIMIT ?"
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	conversations := make([]client.Conversation, 0)
	for rows.Next() {
		var item client.Conversation
		var members string
		var preview client.MessagePreview
		if err := rows.Scan(&item.ID, &item.Kind, &item.Topic, &item.ThreadType, &members,
			&preview.ID, &preview.Sender, &preview.SenderName, &preview.Text,
			&preview.Content, &preview.Time, &preview.MessageType); err != nil {
			return nil, err
		}
		if members != "" && members != "null" {
			if err := json.Unmarshal([]byte(members), &item.Members); err != nil {
				return nil, err
			}
		}
		if preview.ID != "" || preview.Text != "" || preview.Content != "" {
			item.LastMessage = &preview
		}
		conversations = append(conversations, item)
	}
	return conversations, rows.Err()
}
