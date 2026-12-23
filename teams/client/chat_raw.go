package client

import (
	"encoding/json"
)

type rawConversation struct {
	ID               string          `json:"id"`
	ThreadProperties map[string]any  `json:"threadProperties"`
	MemberProperties json.RawMessage `json:"memberProperties"`
	LastMessage      *rawMessage     `json:"lastMessage"`
}

type rawMessage struct {
	ID                  string          `json:"id"`
	MessageType         string          `json:"messagetype"`
	ContentType         string          `json:"contenttype"`
	Content             string          `json:"content"`
	From                json.RawMessage `json:"from"`
	IMDisplayName       string          `json:"imdisplayname"`
	OriginalArrivalTime json.RawMessage `json:"originalarrivaltime"`
	ComposeTime         string          `json:"composetime"`
	RootMessageID       string          `json:"rootMessageId"`
	SequenceID          json.RawMessage `json:"sequenceId"`
	ConversationID      string          `json:"conversationid"`
	ReplyCount          int             `json:"replyCount"`
}

type pagingMetadata struct {
	BackwardLink string `json:"backwardLink"`
}

type rawConversationsResponse struct {
	Conversations []rawConversation `json:"conversations"`
	Metadata      pagingMetadata    `json:"_metadata"`
}

type rawMessagesResponse struct {
	Messages []rawMessage   `json:"messages"`
	Metadata pagingMetadata `json:"_metadata"`
}
