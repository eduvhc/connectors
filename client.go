package teams

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	session *Session
}

func NewClient(cfg Config) *Client {
	return &Client{session: NewSession(cfg)}
}

func (c *Client) Session() *Session {
	return c.session
}

type AudienceStatus struct {
	Resource string `json:"resource"`
	OK       bool   `json:"ok"`
	Error    string `json:"error,omitempty"`
}

type AuthStatus struct {
	SignedIn            bool             `json:"signedIn"`
	User                string           `json:"user,omitempty"`
	NeedsLogin          bool             `json:"needsLogin"`
	RenewsAutomatically bool             `json:"renewsAutomatically"`
	Audiences           []AudienceStatus `json:"audiences"`
	AuthzOK             bool             `json:"authzOk"`
	Region              string           `json:"region,omitempty"`
	ChatService         string           `json:"chatService,omitempty"`
	AuthzError          string           `json:"authzError,omitempty"`
}

func isAuthFailure(err error) bool {
	var authErr *AuthError
	return errors.As(err, &authErr)
}

func (c *Client) AuthStatus(ctx context.Context) AuthStatus {
	doc := c.session.loadToken()
	status := AuthStatus{SignedIn: doc.RefreshToken != "", User: doc.User, NeedsLogin: doc.RefreshToken == ""}
	for _, resource := range []string{AudienceSpaces, AudienceGraph} {
		check := AudienceStatus{Resource: resource}
		if _, err := c.session.accessToken(ctx, resource); err != nil {
			check.Error = err.Error()
			if isAuthFailure(err) {
				status.NeedsLogin = true
			}
		} else {
			check.OK = true
		}
		status.Audiences = append(status.Audiences, check)
	}
	if !status.SignedIn {
		return status
	}
	skype, err := c.session.skypeSession(ctx)
	if err != nil {
		status.AuthzError = err.Error()
		if isAuthFailure(err) {
			status.NeedsLogin = true
		}
		return status
	}
	status.AuthzOK = true
	status.Region = skype.Region
	status.ChatService = skype.ChatBase
	status.RenewsAutomatically = !status.NeedsLogin
	return status
}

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
}

type MessageOptions struct {
	Limit      int
	ThreadRoot string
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
}

type CalendarOptions struct {
	From  time.Time
	Until time.Time
	Limit int
}

type rawConversation struct {
	ID               string          `json:"id"`
	Type             string          `json:"type"`
	ThreadProperties map[string]any  `json:"threadProperties"`
	MemberProperties json.RawMessage `json:"memberProperties"`
	LastMessage      *rawMessage     `json:"lastMessage"`
}

type rawMessage struct {
	ID                  string          `json:"id"`
	ClientMessageID     string          `json:"clientmessageid"`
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
}

type rawConversationsResponse struct {
	Conversations []rawConversation `json:"conversations"`
	Metadata      struct {
		BackwardLink string `json:"backwardLink"`
	} `json:"_metadata"`
}

type rawMessagesResponse struct {
	Messages []rawMessage `json:"messages"`
	Metadata struct {
		BackwardLink string `json:"backwardLink"`
	} `json:"_metadata"`
}

func stringField(values map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}

func cleanName(name string) string {
	return strings.TrimSpace(name)
}

func (c *Client) conversations(ctx context.Context, limit int, kind string) ([]Conversation, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 1000 {
		limit = 1000
	}
	skype, err := c.session.skypeSession(ctx)
	if err != nil {
		return nil, err
	}
	headers := map[string]string{"Authentication": "skypetoken=" + skype.SkypeToken}
	pageSize := 200
	if kind == "" && limit < pageSize {
		pageSize = limit
	}
	target := skype.ChatBase + "/v1/users/ME/conversations?view=msnp24Equivalent&pageSize=" + strconv.Itoa(pageSize) + "&startTime=1"
	out := []Conversation{}
	for len(out) < limit && target != "" {
		body, _, err := c.session.getWithRetry(ctx, target, headers)
		if err != nil {
			return nil, err
		}
		var page rawConversationsResponse
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, &APIError{Status: 200, Body: "unreadable conversations response"}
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

func resolveNextLink(link, base string) string {
	if link == "" {
		return ""
	}
	if strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "https://") {
		return link
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(link, "/")
}

func convertConversation(item rawConversation) Conversation {
	id := item.ID
	kind := "other"
	if strings.Contains(id, "@thread.tacv2") || strings.Contains(id, "@thread.skype") {
		kind = "channel"
	} else if strings.HasPrefix(id, "19:") {
		kind = "chat"
	}
	conv := Conversation{
		ID:         id,
		Kind:       kind,
		Topic:      stringField(item.ThreadProperties, "topic", "spaceThreadTopic"),
		ThreadType: stringField(item.ThreadProperties, "threadType", "threadSubType", "productThreadType"),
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
	seen := map[string]bool{}
	out := []string{}
	var walk func(any)
	walk = func(value any) {
		switch typed := value.(type) {
		case []any:
			for _, item := range typed {
				walk(item)
			}
		case map[string]any:
			if name, ok := typed["displayName"].(string); ok && name != "" {
				name = cleanName(name)
				if !seen[name] {
					seen[name] = true
					out = append(out, name)
				}
				return
			}
			if name, ok := typed["friendlyName"].(string); ok && name != "" {
				name = cleanName(name)
				if !seen[name] {
					seen[name] = true
					out = append(out, name)
				}
				return
			}
			for _, child := range typed {
				walk(child)
			}
		}
	}
	walk(decoded)
	sort.Strings(out)
	return out
}

func (c *Client) Chats(ctx context.Context, limit int) ([]Conversation, error) {
	return c.conversations(ctx, limit, "chat")
}

func (c *Client) Conversations(ctx context.Context, limit int) ([]Conversation, error) {
	return c.conversations(ctx, limit, "")
}

func (c *Client) Messages(ctx context.Context, conversationID string, options MessageOptions) ([]Message, error) {
	limit := options.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 1000 {
		limit = 1000
	}
	skype, err := c.session.skypeSession(ctx)
	if err != nil {
		return nil, err
	}
	headers := map[string]string{"Authentication": "skypetoken=" + skype.SkypeToken}
	targetID := conversationID
	if options.ThreadRoot != "" {
		targetID = conversationID + ";messageid=" + options.ThreadRoot
	}
	pageSize := limit
	if pageSize > 200 {
		pageSize = 200
	}
	query := url.Values{}
	query.Set("view", "msnp24Equivalent")
	query.Set("pageSize", strconv.Itoa(pageSize))
	query.Set("startTime", "1")
	target := skype.ChatBase + "/v1/users/ME/conversations/" + url.PathEscape(targetID) + "/messages?" + query.Encode()
	raw := []Message{}
	for len(raw) < limit && target != "" {
		body, _, err := c.session.getWithRetry(ctx, target, headers)
		if err != nil {
			return nil, err
		}
		var page rawMessagesResponse
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, &APIError{Status: 200, Body: "unreadable messages response"}
		}
		for _, item := range page.Messages {
			raw = append(raw, convertMessage(item))
		}
		target = resolveNextLink(page.Metadata.BackwardLink, skype.ChatBase)
	}
	for left, right := 0, len(raw)-1; left < right; left, right = left+1, right-1 {
		raw[left], raw[right] = raw[right], raw[left]
	}
	if len(raw) > limit {
		raw = raw[len(raw)-limit:]
	}
	return raw, nil
}

func convertMessage(item rawMessage) Message {
	sender, senderName := parseSender(item.From)
	senderName = cleanName(senderName)
	if senderName == "" {
		senderName = cleanName(item.IMDisplayName)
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
	}
}

func rawScalar(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return typed
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		return ""
	}
}

func parseSender(raw json.RawMessage) (string, string) {
	if len(raw) == 0 {
		return "", ""
	}
	var asString string
	if json.Unmarshal(raw, &asString) == nil {
		return asString, ""
	}
	var object map[string]any
	if json.Unmarshal(raw, &object) == nil {
		sender := stringField(object, "mri", "id", "userPrincipalName")
		name := stringField(object, "displayName", "friendlyName", "name")
		return sender, name
	}
	return "", ""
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
		seconds := asNumber
		if seconds > 1e12 {
			seconds = seconds / 1000
		}
		return time.Unix(int64(seconds), 0).UTC().Format(time.RFC3339)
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
		if numeric > 1e12 {
			numeric = numeric / 1000
		}
		return time.Unix(int64(numeric), 0).UTC().Format(time.RFC3339)
	}
	return value
}

var (
	htmlBreak = regexp.MustCompile(`(?i)<(br\s*/?|/p|/div|/li|/tr)>`)
	htmlTag   = regexp.MustCompile(`(?s)<[^>]*>`)
	htmlSpace = regexp.MustCompile(`[ \t\r\f\v]+`)
)

func htmlToText(content string) string {
	if content == "" {
		return ""
	}
	text := htmlBreak.ReplaceAllString(content, "\n")
	text = htmlTag.ReplaceAllString(text, "")
	text = html.UnescapeString(text)
	text = strings.ReplaceAll(text, "\u00a0", " ")
	lines := strings.Split(text, "\n")
	out := []string{}
	for _, line := range lines {
		cleaned := strings.TrimSpace(htmlSpace.ReplaceAllString(line, " "))
		if cleaned != "" {
			out = append(out, cleaned)
		}
	}
	return strings.Join(out, "\n")
}

type graphPage[T any] struct {
	Value    []T    `json:"value"`
	NextLink string `json:"@odata.nextLink"`
}

func (c *Client) Teams(ctx context.Context) ([]Team, error) {
	teams := []Team{}
	target := c.session.cfg.GraphBase + "/me/joinedTeams?$select=id,displayName,description"
	for target != "" {
		body, _, err := c.session.graphGet(ctx, target)
		if err != nil {
			return nil, err
		}
		var page graphPage[Team]
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, &APIError{Status: 200, Body: "unreadable teams response"}
		}
		teams = append(teams, page.Value...)
		target = page.NextLink
	}
	sort.Slice(teams, func(i, j int) bool {
		return strings.ToLower(teams[i].DisplayName) < strings.ToLower(teams[j].DisplayName)
	})
	return teams, nil
}

func (c *Client) Channels(ctx context.Context) ([]Channel, error) {
	teams, err := c.Teams(ctx)
	if err != nil {
		return nil, err
	}
	channels := []Channel{}
	for _, team := range teams {
		target := c.session.cfg.GraphBase + "/teams/" + url.PathEscape(team.ID) + "/channels?$select=id,displayName,description,membershipType,webUrl"
		for target != "" {
			body, _, err := c.session.graphGet(ctx, target)
			if err != nil {
				return nil, err
			}
			var page graphPage[Channel]
			if err := json.Unmarshal(body, &page); err != nil {
				return nil, &APIError{Status: 200, Body: "unreadable channels response"}
			}
			for _, channel := range page.Value {
				channel.TeamID = team.ID
				channel.TeamName = team.DisplayName
				channels = append(channels, channel)
			}
			target = page.NextLink
		}
	}
	sort.Slice(channels, func(i, j int) bool {
		left := strings.ToLower(channels[i].TeamName + "\x00" + channels[i].DisplayName)
		right := strings.ToLower(channels[j].TeamName + "\x00" + channels[j].DisplayName)
		return left < right
	})
	return channels, nil
}

type graphEvent struct {
	ID        string    `json:"id"`
	Subject   string    `json:"subject"`
	Start     TimePoint `json:"start"`
	End       TimePoint `json:"end"`
	Organizer struct {
		EmailAddress Organizer `json:"emailAddress"`
	} `json:"organizer"`
	Location struct {
		DisplayName string `json:"displayName"`
	} `json:"location"`
	OnlineMeeting *struct {
		JoinURL string `json:"joinUrl"`
	} `json:"onlineMeeting"`
	IsAllDay       bool   `json:"isAllDay"`
	ShowAs         string `json:"showAs"`
	ResponseStatus struct {
		Response string `json:"response"`
	} `json:"responseStatus"`
	WebLink     string `json:"webLink"`
	BodyPreview string `json:"bodyPreview"`
}

func (c *Client) Calendar(ctx context.Context, options CalendarOptions) ([]CalendarEvent, error) {
	from := options.From
	if from.IsZero() {
		from = c.session.cfg.Now()
	}
	until := options.Until
	if until.IsZero() {
		until = from.AddDate(0, 0, 7)
	}
	if !until.After(from) {
		return nil, fmt.Errorf("calendar end must be after start")
	}
	limit := options.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	query := url.Values{}
	query.Set("startDateTime", from.UTC().Format("2006-01-02T15:04:05Z"))
	query.Set("endDateTime", until.UTC().Format("2006-01-02T15:04:05Z"))
	query.Set("$select", "id,subject,start,end,organizer,location,onlineMeeting,isAllDay,showAs,responseStatus,webLink,bodyPreview")
	query.Set("$orderby", "start/dateTime")
	top := limit
	if top > 100 {
		top = 100
	}
	query.Set("$top", strconv.Itoa(top))
	target := c.session.cfg.GraphBase + "/me/calendarView?" + query.Encode()
	events := []CalendarEvent{}
	for target != "" && len(events) < limit {
		body, _, err := c.session.graphGet(ctx, target)
		if err != nil {
			return nil, err
		}
		var page graphPage[graphEvent]
		if err := json.Unmarshal(body, &page); err != nil {
			return nil, &APIError{Status: 200, Body: "unreadable calendar response"}
		}
		for _, event := range page.Value {
			converted := CalendarEvent{
				ID:          event.ID,
				Subject:     event.Subject,
				Start:       event.Start,
				End:         event.End,
				Organizer:   event.Organizer.EmailAddress,
				Location:    event.Location.DisplayName,
				IsAllDay:    event.IsAllDay,
				ShowAs:      event.ShowAs,
				Response:    event.ResponseStatus.Response,
				WebLink:     event.WebLink,
				BodyPreview: htmlToText(event.BodyPreview),
			}
			if event.OnlineMeeting != nil && event.OnlineMeeting.JoinURL != "" {
				converted.Online = true
				converted.JoinURL = event.OnlineMeeting.JoinURL
			}
			events = append(events, converted)
			if len(events) >= limit {
				break
			}
		}
		target = page.NextLink
	}
	return events, nil
}
