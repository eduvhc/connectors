package sqlite

type migration struct {
	version    int
	statements []string
}

const (
	defaultQueryLimit = 50
	maxPeopleResults  = 100
)

var migrations = []migration{
	{
		version: 1,
		statements: []string{
			`CREATE TABLE conversations (
  id TEXT PRIMARY KEY,
  kind TEXT NOT NULL DEFAULT '',
  topic TEXT NOT NULL DEFAULT '',
  thread_type TEXT NOT NULL DEFAULT '',
  members_json TEXT NOT NULL DEFAULT '[]',
  last_message_id TEXT NOT NULL DEFAULT '',
  last_message_sender TEXT NOT NULL DEFAULT '',
  last_message_sender_name TEXT NOT NULL DEFAULT '',
  last_message_text TEXT NOT NULL DEFAULT '',
  last_message_content TEXT NOT NULL DEFAULT '',
  last_message_time TEXT NOT NULL DEFAULT '',
  last_message_type TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL
)`,
			`CREATE INDEX idx_conversations_kind_time ON conversations(kind, last_message_time DESC)`,
			`CREATE TABLE messages (
  id TEXT PRIMARY KEY,
  conversation_id TEXT NOT NULL,
  root_message_id TEXT NOT NULL DEFAULT '',
  sender_mri TEXT NOT NULL DEFAULT '',
  sender_name TEXT NOT NULL DEFAULT '',
  time_utc TEXT NOT NULL DEFAULT '',
  content_html TEXT NOT NULL DEFAULT '',
  content_text TEXT NOT NULL DEFAULT '',
  content_type TEXT NOT NULL DEFAULT '',
  message_type TEXT NOT NULL DEFAULT '',
  sequence_id TEXT NOT NULL DEFAULT '',
  fetched_at TEXT NOT NULL
)`,
			`CREATE INDEX idx_messages_conversation_time ON messages(conversation_id, time_utc)`,
			`CREATE INDEX idx_messages_sender_time ON messages(sender_mri, time_utc)`,
			`CREATE INDEX idx_messages_root ON messages(conversation_id, root_message_id)`,
			`CREATE TABLE people (
  mri TEXT PRIMARY KEY,
  name TEXT NOT NULL DEFAULT '',
  email TEXT NOT NULL DEFAULT '',
  job_title TEXT NOT NULL DEFAULT '',
  department TEXT NOT NULL DEFAULT '',
  updated_at TEXT NOT NULL
)`,
			`CREATE INDEX idx_people_name ON people(name COLLATE NOCASE)`,
			`CREATE INDEX idx_people_email ON people(email COLLATE NOCASE)`,
			`CREATE TABLE sync_state (
  conversation_id TEXT PRIMARY KEY,
  newest_message_id TEXT NOT NULL DEFAULT '',
  last_sync_at TEXT NOT NULL DEFAULT '',
  last_error TEXT NOT NULL DEFAULT ''
)`,
		},
	},
	{
		version: 2,
		statements: []string{
			`ALTER TABLE messages DROP COLUMN content_html`,
			`ALTER TABLE conversations DROP COLUMN last_message_content`,
		},
	},
}
