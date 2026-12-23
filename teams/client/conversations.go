package client

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

func conversationKind(id string) string {
	if strings.Contains(id, channelThreadSuffix) || strings.Contains(id, legacyChannelThreadSuffix) {
		return ConversationKindChannel
	}
	if strings.HasPrefix(id, chatIDPrefix) {
		return ConversationKindChat
	}
	return ConversationKindOther
}

func convertConversation(item rawConversation) Conversation {
	conv := Conversation{
		ID:         item.ID,
		Kind:       conversationKind(item.ID),
		Topic:      firstString(item.ThreadProperties, "topic", "spaceThreadTopic"),
		ThreadType: firstString(item.ThreadProperties, "threadType", "threadSubType", "productThreadType"),
		Members:    memberNames(item.MemberProperties),
	}
	if item.LastMessage != nil {
		preview := convertMessage(*item.LastMessage)
		conv.LastMessage = &MessagePreview{
			ID:          preview.ID,
			Sender:      preview.Sender,
			SenderName:  preview.SenderName,
			Text:        preview.Text,
			Content:     preview.Content,
			MessageType: preview.MessageType,
			Time:        preview.Time,
		}
	}
	return conv
}

func memberNames(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var decoded any
	if json.Unmarshal(raw, &decoded) != nil {
		return nil
	}
	seen := map[string]struct{}{}
	var names []string
	var walk func(any)
	walk = func(value any) {
		switch typed := value.(type) {
		case []any:
			for _, item := range typed {
				walk(item)
			}
		case map[string]any:
			if name := strings.TrimSpace(firstString(typed, "displayName", "friendlyName")); name != "" {
				if _, exists := seen[name]; !exists {
					seen[name] = struct{}{}
					names = append(names, name)
				}
				return
			}
			for _, child := range typed {
				walk(child)
			}
		}
	}
	walk(decoded)
	slices.Sort(names)
	return names
}

func (c *Client) conversations(ctx context.Context, limit int, kind string) ([]Conversation, error) {
	limit = clampLimit(limit, DefaultChatLimit)
	skype, err := c.session.skypeSession(ctx)
	if err != nil {
		return nil, err
	}
	headers := c.session.cfg.Identity.chatHeaders(skype.SkypeToken)
	pageSize := maxPageSize
	if kind == "" && limit < pageSize {
		pageSize = limit
	}
	query := url.Values{}
	query.Set(queryView, chatView)
	query.Set(queryPageSize, strconv.Itoa(pageSize))
	query.Set(queryStartTime, "1")
	target := skype.ChatBase + "/v1/users/ME/conversations?" + query.Encode()
	var out []Conversation
	for len(out) < limit && target != "" {
		body, err := c.session.getWithRetry(ctx, target, headers)
		if err != nil {
			return nil, err
		}
		var page rawConversationsResponse
		if err := decodeResponse(body, &page, "conversations"); err != nil {
			return nil, err
		}
		for _, item := range page.Conversations {
			conv := convertConversation(item)
			if kind != "" && conv.Kind != kind {
				continue
			}
			out = append(out, conv)
			if len(out) >= limit {
				break
			}
		}
		target = resolveNextLink(page.Metadata.BackwardLink, skype.ChatBase)
	}
	return out, nil
}

func (c *Client) Chats(ctx context.Context, limit int) ([]Conversation, error) {
	return c.conversations(ctx, limit, ConversationKindChat)
}

func (c *Client) Conversations(ctx context.Context, limit int) ([]Conversation, error) {
	return c.conversations(ctx, limit, "")
}
