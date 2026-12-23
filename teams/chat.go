package teams

import (
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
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

func clampLimit(limit, fallback int) int {
	if limit <= 0 {
		return fallback
	}
	return min(limit, maxListLimit)
}

func decodeResponse(body []byte, target any, name string) error {
	if err := json.Unmarshal(body, target); err != nil {
		return &APIError{Status: http.StatusOK, Body: "unreadable " + name + " response"}
	}
	return nil
}

func firstString(values map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, _ := values[key].(string); value != "" {
			return value
		}
	}
	return ""
}

func resolveNextLink(link, base string) string {
	if link == "" {
		return ""
	}
	if strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://") {
		return link
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(link, "/")
}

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
	headers := c.session.cfg.Identity.chatHeaders(skype.SkypeToken)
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
	result := MessageResult{}
	for target != "" && len(result.Messages) < limit {
		body, err := c.session.getWithRetry(ctx, target, headers)
		if err != nil {
			return MessageResult{}, err
		}
		var page rawMessagesResponse
		if err := decodeResponse(body, &page, "messages"); err != nil {
			return MessageResult{}, err
		}
		result.Scanned += len(page.Messages)
		for _, item := range page.Messages {
			message := convertMessage(item)
			if query.FromMRI != "" && !strings.EqualFold(message.Sender, query.FromMRI) {
				continue
			}
			result.Messages = append(result.Messages, message)
		}
		target = resolveNextLink(page.Metadata.BackwardLink, skype.ChatBase)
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
		Text:           htmlToText(item.Content),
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

func formatUnix(value float64) string {
	if value > 1e12 {
		value /= 1000
	}
	return time.Unix(int64(value), 0).UTC().Format(time.RFC3339)
}

func parseFlexTime(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var asString string
	if json.Unmarshal(raw, &asString) == nil {
		return parseTimeString(asString)
	}
	var asNumber float64
	if json.Unmarshal(raw, &asNumber) == nil {
		return formatUnix(asNumber)
	}
	return ""
}

func parseTimeString(value string) string {
	if value == "" {
		return ""
	}
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed.UTC().Format(time.RFC3339)
	}
	if numeric, err := strconv.ParseFloat(value, 64); err == nil {
		return formatUnix(numeric)
	}
	return value
}

var (
	htmlReply = regexp.MustCompile(`(?is)<blockquote[^>]*schema\.skype\.com/Reply.*?</blockquote>`)
	htmlBreak = regexp.MustCompile(`(?i)<(br\s*/?|/p|/div|/li|/tr)>`)
	htmlTag   = regexp.MustCompile(`(?s)<[^>]*>`)
	htmlSpace = regexp.MustCompile(`[ \t\r\f\v]+`)
)

func htmlToText(content string) string {
	if content == "" {
		return ""
	}
	text := htmlReply.ReplaceAllString(content, "\n")
	text = htmlBreak.ReplaceAllString(text, "\n")
	text = htmlTag.ReplaceAllString(text, "")
	text = html.UnescapeString(text)
	text = strings.ReplaceAll(text, "\u00a0", " ")
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if cleaned := strings.TrimSpace(htmlSpace.ReplaceAllString(line, " ")); cleaned != "" {
			lines = append(lines, cleaned)
		}
	}
	return strings.Join(lines, "\n")
}
