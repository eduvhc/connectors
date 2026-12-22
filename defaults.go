package teams

import "time"

const (
	DefaultClientID    = "1fec8e78-bce4-4aaf-ab1b-5451cc387264"
	DefaultTenant      = "organizations"
	DefaultMargin      = 300
	DefaultMaxResponse = 16 << 20
	AudienceSpaces     = "https://api.spaces.skype.com"
	AudienceGraph      = "https://graph.microsoft.com"
	AudiencePresence   = "https://presence.teams.microsoft.com"

	DefaultChatLimit     = 50
	DefaultMessageLimit  = 50
	DefaultCalendarDays  = 7
	DefaultCalendarLimit = 100
	maxListLimit         = 1000
	maxPageSize          = 200
	calendarPageSize     = 100

	defaultGraphBase    = "https://graph.microsoft.com/v1.0"
	defaultAuthzURL     = "https://authsvc.teams.microsoft.com/v1.0/authz"
	defaultPresenceBase = "https://presence.teams.microsoft.com/v1/me"
	defaultTokenBase    = "https://login.microsoftonline.com/%s/oauth2/v2.0/token"
	defaultDeviceBase   = "https://login.microsoftonline.com/%s/oauth2/v2.0/devicecode"
	scopeSuffix         = "/.default openid profile offline_access"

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
	maxRequestAttempts      = 3
	retryBaseDelay          = 500 * time.Millisecond
	maxRetryAfter           = 30 * time.Second
	defaultCalendarTimezone = "UTC"

	tokenFileName     = "token.json"
	tokenLockFileName = "token.lock"
	tokenTempSuffix   = ".new"
	privateFileMode   = 0o600
	privateDirMode    = 0o700
)
