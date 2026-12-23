package client

import "time"

const (
	DefaultClientID    = "1fec8e78-bce4-4aaf-ab1b-5451cc387264"
	DefaultTenant      = "organizations"
	DefaultMargin      = 300
	DefaultMaxResponse = 16 << 20
	AudienceSpaces     = "https://api.spaces.skype.com"
	AudienceGraph      = "https://graph.microsoft.com"
	AudiencePresence   = "https://presence.teams.microsoft.com"

	DefaultChatLimit        = 50
	DefaultMessageLimit     = 50
	DefaultMessageScanLimit = 1000
	maxMessageScanLimit     = 10000
	DefaultCalendarDays     = 7
	DefaultCalendarLimit    = 100
	maxListLimit            = 1000
	maxPageSize             = 200
	calendarPageSize        = 100

	ConversationKindChat    = "chat"
	ConversationKindChannel = "channel"
	ConversationKindOther   = "other"

	defaultGraphBase    = "https://graph.microsoft.com/v1.0"
	defaultAuthzURL     = "https://authsvc.teams.microsoft.com/v1.0/authz"
	defaultPresenceBase = AudiencePresence + "/v1/me"
	defaultTokenBase    = "https://login.microsoftonline.com/%s/oauth2/v2.0/token"
	defaultDeviceBase   = "https://login.microsoftonline.com/%s/oauth2/v2.0/devicecode"
	scopeSuffix         = "/.default openid profile offline_access"

	presencePath                  = "/presence"
	presenceEndpointsPath         = "/endpoints/"
	presenceReportActivityPath    = "/reportmyactivity/"
	presenceForceAvailabilityPath = "/forceavailability/"
	presenceDeviceWeb             = "Web"

	chatView                  = "msnp24Equivalent"
	queryView                 = "view"
	queryPageSize             = "pageSize"
	queryStartTime            = "startTime"
	querySelect               = "$select"
	queryOrderBy              = "$orderby"
	queryTop                  = "$top"
	queryStartDateTime        = "startDateTime"
	queryEndDateTime          = "endDateTime"
	graphTeamsSelect          = "id,displayName,description"
	graphPeopleSelect         = "id,displayName,mail,userPrincipalName,jobTitle,department"
	graphChannelsSelect       = "id,displayName,description,membershipType,webUrl"
	graphCalendarSelect       = "id,subject,start,end,organizer,location,onlineMeeting,isAllDay,showAs,responseStatus,webLink,bodyPreview"
	graphCalendarSelectBody   = graphCalendarSelect + ",body"
	graphCalendarOrder        = "start/dateTime"
	graphDateTimeFormat       = "2006-01-02T15:04:05Z"
	channelThreadSuffix       = "@thread.tacv2"
	legacyChannelThreadSuffix = "@thread.skype"
	orgIDPrefix               = "8:orgid:"
	chatIDPrefix              = "19:"
	threadMessageSeparator    = ";messageid="

	formClientID     = "client_id"
	formGrantType    = "grant_type"
	formRefreshToken = "refresh_token"
	formScope        = "scope"
	formDeviceCode   = "device_code"
	grantRefresh     = "refresh_token"
	grantDeviceCode  = "urn:ietf:params:oauth:grant-type:device_code"

	defaultHTTPTimeout      = 30 * time.Second
	defaultTokenLifetime    = time.Hour
	defaultSkypeLifetime    = 45 * time.Minute
	defaultDeviceCodeTTL    = 900
	defaultDeviceCodeEvery  = 1
	slowDownIncrement       = 5
	defaultLockWait         = 2 * defaultHTTPTimeout
	lockPollInterval        = 25 * time.Millisecond
	saveAttempts            = 3
	maxRequestAttempts      = 3
	retryBaseDelay          = 500 * time.Millisecond
	maxRetryAfter           = 30 * time.Second
	defaultCalendarTimezone = "UTC"

	tokenFileName     = "token.json"
	tokenLockFileName = "token.lock"
	privateFileMode   = 0o600
)
