package client

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/eduvhc/connectors/kit/text"
)

func (c *Client) Messages(ctx context.Context, conversationID string, options MessageOptions) ([]Message, error) {
	result, err := c.QueryMessages(ctx, conversationID, MessageQuery{
		Limit:      options.Limit,
		ThreadRoot: options.ThreadRoot,
	})
	return result.Messages, err
}

func (c *Client) QueryMessages(ctx context.Context, conversationID string, query MessageQuery) (MessageResult, error) {
	limit := clampLimit(query.Limit, DefaultMessageLimit)
	scanLimit := query.ScanLimit
	if scanLimit <= 0 {
		scanLimit = DefaultMessageScanLimit
	}
	if scanLimit > maxMessageScanLimit {
		scanLimit = maxMessageScanLimit
	}
	skype, err := c.session.skypeSession(ctx)
	if err != nil {
		return MessageResult{}, err
	}
	targetID := conversationID
	if query.ThreadRoot != "" {
		targetID += threadMessageSeparator + query.ThreadRoot
	}
	pageSize := limit
	if query.FromMRI != "" || pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	params := url.Values{}
	params.Set(queryView, chatView)
	params.Set(queryPageSize, strconv.Itoa(pageSize))
	params.Set(queryStartTime, "1")
	target := skype.ChatBase + "/v1/users/ME/conversations/" + url.PathEscape(targetID) + "/messages?" + params.Encode()
	pages, err := newPager(skype.ChatBase)
	if err != nil {
		return MessageResult{}, err
	}
	result := MessageResult{}
	for target != "" && len(result.Messages) < limit {
		if err := pages.visit(target); err != nil {
			return MessageResult{}, err
		}
		body, err := c.session.chatGet(ctx, skype, target)
		if err != nil {
			return MessageResult{}, err
		}
		var page rawMessagesResponse
		if err := decodeResponse(body, &page, "messages"); err != nil {
			return MessageResult{}, err
		}
		result.Scanned += len(page.Messages)
		reachedKnown := false
		for _, item := range page.Messages {
			if query.StopAtID != "" && item.ID == query.StopAtID {
				reachedKnown = true
				break
			}
			message := convertMessage(item)
			if query.FromMRI != "" && !strings.EqualFold(message.Sender, query.FromMRI) {
				continue
			}
			result.Messages = append(result.Messages, message)
		}
		if reachedKnown {
			break
		}
		if target, err = pages.next(page.Metadata.BackwardLink); err != nil {
			return MessageResult{}, err
		}
		if query.FromMRI != "" && len(result.Messages) < limit && result.Scanned >= scanLimit {
			result.Truncated = target != ""
			break
		}
	}
	slices.Reverse(result.Messages)
	if len(result.Messages) > limit {
		result.Messages = result.Messages[len(result.Messages)-limit:]
	}
	return result, nil
}

func convertMessage(item rawMessage) Message {
	sender, senderName := parseSender(item.From)
	senderName = strings.TrimSpace(senderName)
	if senderName == "" {
		senderName = strings.TrimSpace(item.IMDisplayName)
	}
	at := parseFlexTime(item.OriginalArrivalTime)
	if at == "" {
		at = parseTimeString(item.ComposeTime)
	}
	return Message{
		ID:             item.ID,
		ConversationID: item.ConversationID,
		RootMessageID:  item.RootMessageID,
		Sender:         sender,
		SenderName:     senderName,
		Text:           text.FromHTML(item.Content),
		Content:        item.Content,
		ContentType:    item.ContentType,
		MessageType:    item.MessageType,
		Time:           at,
		SequenceID:     rawScalar(item.SequenceID),
		ReplyCount:     item.ReplyCount,
	}
}

func rawScalar(raw json.RawMessage) string {
	var value any
	if len(raw) == 0 || json.Unmarshal(raw, &value) != nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	}
	return ""
}

func normalizeMRI(value string) string {
	value = strings.TrimSpace(value)
	if index := strings.LastIndex(value, "/"); index >= 0 {
		value = value[index+1:]
	}
	return value
}

func parseSender(raw json.RawMessage) (string, string) {
	if len(raw) == 0 {
		return "", ""
	}
	var asString string
	if json.Unmarshal(raw, &asString) == nil {
		return normalizeMRI(asString), ""
	}
	var object map[string]any
	if json.Unmarshal(raw, &object) == nil {
		return normalizeMRI(firstString(object, "mri", "id", "userPrincipalName")), firstString(object, "displayName", "friendlyName", "name")
	}
	return "", ""
}
