package app

import (
	"context"
	"slices"
	"strings"
	"time"

	teams "github.com/eduvhc/tms/teams"
)

type SyncOptions struct {
	ConversationID          string
	ConversationLimit       int
	MessagesPerConversation int
}

type SyncError struct {
	ConversationID string `json:"conversationId"`
	Error          string `json:"error"`
}

type SyncReport struct {
	Conversations int         `json:"conversations"`
	Messages      int         `json:"messages"`
	People        int         `json:"people"`
	Errors        []SyncError `json:"errors,omitempty"`
}

func (s *Service) Sync(ctx context.Context, options SyncOptions) (SyncReport, error) {
	conversationLimit := options.ConversationLimit
	if conversationLimit <= 0 {
		conversationLimit = DefaultSyncConversations
	}
	messageLimit := options.MessagesPerConversation
	if messageLimit <= 0 {
		messageLimit = DefaultSyncMessages
	}
	report := SyncReport{}
	var conversations []teams.Conversation
	if options.ConversationID != "" {
		conversations = []teams.Conversation{{ID: options.ConversationID}}
	} else {
		fetched, err := s.source.Conversations(ctx, conversationLimit)
		if err != nil {
			return report, err
		}
		for _, conversation := range fetched {
			if !syncableConversation(conversation) {
				continue
			}
			conversations = append(conversations, conversation)
		}
		if len(conversations) > 0 {
			if err := s.store.UpsertConversations(ctx, conversations); err != nil {
				return report, err
			}
		}
	}
	report.Conversations = len(conversations)
	seenPeople := map[string]struct{}{}
	for _, conversation := range conversations {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		messages, people, err := s.syncConversation(ctx, conversation.ID, messageLimit)
		if err != nil {
			report.Errors = append(report.Errors, SyncError{ConversationID: conversation.ID, Error: err.Error()})
			s.recordSyncFailure(ctx, conversation.ID, err)
			continue
		}
		report.Messages += len(messages)
		for _, person := range people {
			seenPeople[person.MRI] = struct{}{}
		}
	}
	report.People = len(seenPeople)
	return report, nil
}

func (s *Service) syncConversation(ctx context.Context, conversationID string, messageLimit int) ([]teams.Message, []teams.Person, error) {
	previous, err := s.store.SyncState(ctx, conversationID)
	if err != nil {
		return nil, nil, err
	}
	result, err := s.source.QueryMessages(ctx, conversationID, teams.MessageQuery{Limit: messageLimit})
	if err != nil {
		return nil, nil, err
	}
	messages := result.Messages
	if len(messages) > 0 {
		if err := s.store.UpsertMessages(ctx, conversationID, messages); err != nil {
			return nil, nil, err
		}
	}
	people := peopleFromMessages(messages)
	if len(people) > 0 {
		if err := s.store.UpsertPeople(ctx, people); err != nil {
			return nil, nil, err
		}
	}
	newest := previous.NewestMessageID
	if len(messages) > 0 && messages[len(messages)-1].ID != "" {
		newest = messages[len(messages)-1].ID
	}
	if err := s.store.SaveSyncState(ctx, SyncState{
		ConversationID:  conversationID,
		NewestMessageID: newest,
		LastSyncAt:      s.now().UTC().Format(time.RFC3339),
	}); err != nil {
		return nil, nil, err
	}
	return messages, people, nil
}

func (s *Service) recordSyncFailure(ctx context.Context, conversationID string, syncErr error) {
	state, err := s.store.SyncState(ctx, conversationID)
	if err != nil {
		state = SyncState{ConversationID: conversationID}
	}
	state.ConversationID = conversationID
	state.LastSyncAt = s.now().UTC().Format(time.RFC3339)
	state.LastError = syncErr.Error()
	_ = s.store.SaveSyncState(ctx, state)
}

func syncableConversation(conversation teams.Conversation) bool {
	switch conversation.Kind {
	case "", teams.ConversationKindChat, teams.ConversationKindChannel:
		return conversation.ID != ""
	default:
		return false
	}
}

func peopleFromMessages(messages []teams.Message) []teams.Person {
	byMRI := map[string]teams.Person{}
	for _, message := range messages {
		mri := strings.TrimSpace(message.Sender)
		if mri == "" {
			continue
		}
		name := strings.TrimSpace(message.SenderName)
		existing := byMRI[mri]
		if existing.Name == "" || name != "" {
			existing.MRI = mri
			existing.Name = name
		}
		byMRI[mri] = existing
	}
	people := make([]teams.Person, 0, len(byMRI))
	for _, person := range byMRI {
		people = append(people, person)
	}
	slices.SortFunc(people, func(a, b teams.Person) int {
		return strings.Compare(a.MRI, b.MRI)
	})
	return people
}
