package client

import "time"

type MessagePreview struct {
	ID          string `json:"id,omitempty"`
	Sender      string `json:"sender,omitempty"`
	SenderName  string `json:"senderName,omitempty"`
	Text        string `json:"text,omitempty"`
	Content     string `json:"content,omitempty"`
	MessageType string `json:"messageType,omitempty"`
	Time        string `json:"time,omitempty"`
}

type Conversation struct {
	ID          string          `json:"id"`
	Kind        string          `json:"kind"`
	Topic       string          `json:"topic,omitempty"`
	ThreadType  string          `json:"threadType,omitempty"`
	Members     []string        `json:"members,omitempty"`
	LastMessage *MessagePreview `json:"lastMessage,omitempty"`
}

type Message struct {
	ID             string `json:"id"`
	ConversationID string `json:"conversationId,omitempty"`
	RootMessageID  string `json:"rootMessageId,omitempty"`
	Sender         string `json:"sender,omitempty"`
	SenderName     string `json:"senderName,omitempty"`
	Text           string `json:"text"`
	Content        string `json:"content"`
	ContentType    string `json:"contentType,omitempty"`
	MessageType    string `json:"messageType,omitempty"`
	Time           string `json:"time,omitempty"`
	SequenceID     string `json:"sequenceId,omitempty"`
	ReplyCount     int    `json:"replyCount,omitempty"`
}

type MessageOptions struct {
	Limit      int
	ThreadRoot string
}

type MessageQuery struct {
	Limit      int
	ThreadRoot string
	FromMRI    string
	ScanLimit  int
	StopAtID   string
}

type MessageResult struct {
	Messages  []Message
	Scanned   int
	Truncated bool
}

type Team struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Description string `json:"description,omitempty"`
}

type Channel struct {
	ID             string `json:"id"`
	TeamID         string `json:"teamId"`
	TeamName       string `json:"teamName"`
	DisplayName    string `json:"displayName"`
	Description    string `json:"description,omitempty"`
	MembershipType string `json:"membershipType,omitempty"`
	WebURL         string `json:"webUrl,omitempty"`
}

type TimePoint struct {
	DateTime string `json:"dateTime"`
	TimeZone string `json:"timeZone"`
}

type Organizer struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address,omitempty"`
}

type CalendarEvent struct {
	ID          string    `json:"id"`
	Subject     string    `json:"subject"`
	Start       TimePoint `json:"start"`
	End         TimePoint `json:"end"`
	Organizer   Organizer `json:"organizer"`
	Location    string    `json:"location,omitempty"`
	Online      bool      `json:"online"`
	JoinURL     string    `json:"joinUrl,omitempty"`
	IsAllDay    bool      `json:"isAllDay"`
	ShowAs      string    `json:"showAs,omitempty"`
	Response    string    `json:"response,omitempty"`
	WebLink     string    `json:"webLink,omitempty"`
	BodyPreview string    `json:"bodyPreview,omitempty"`
	Body        string    `json:"body,omitempty"`
}

type CalendarOptions struct {
	From        time.Time
	Until       time.Time
	Limit       int
	IncludeBody bool
}
