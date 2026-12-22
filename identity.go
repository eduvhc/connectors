package teams

import (
	"crypto/rand"
	"fmt"
	"os"
)

const (
	DefaultUserAgent      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36 Edg/159.0.4402.72 Teams/26213.1006.5011.1671/49"
	DefaultAcceptLanguage = "en-US,en;q=0.9"
	DefaultAccept         = "application/json"
	DefaultClientVersion  = "1415/25021922252"

	headerAccept         = "Accept"
	headerAcceptLanguage = "Accept-Language"
	headerUserAgent      = "User-Agent"
	headerContentType    = "Content-Type"
	headerAuthorization  = "Authorization"
	headerAuthentication = "Authentication"
	headerPrefer         = "Prefer"
	headerClientVersion  = "x-ms-client-version"
	headerSessionID      = "x-ms-session-id"
	headerCorrelationID  = "x-ms-correlation-id"
	headerRetryAfter     = "Retry-After"
	headerCookie         = "Cookie"

	contentTypeJSON = "application/json"
	contentTypeForm = "application/x-www-form-urlencoded"
)

var processSessionID = newUUID()

type ClientIdentity struct {
	UserAgent      string
	AcceptLanguage string
	ClientVersion  string
	SessionID      string
}

func DefaultIdentity() ClientIdentity {
	identity := ClientIdentity{
		UserAgent:      DefaultUserAgent,
		AcceptLanguage: DefaultAcceptLanguage,
		ClientVersion:  DefaultClientVersion,
		SessionID:      os.Getenv("TEAMS_SESSION_ID"),
	}
	if value := os.Getenv("TEAMS_USER_AGENT"); value != "" {
		identity.UserAgent = value
	}
	if value := os.Getenv("TEAMS_ACCEPT_LANGUAGE"); value != "" {
		identity.AcceptLanguage = value
	}
	if value := os.Getenv("TEAMS_CLIENT_VERSION"); value != "" {
		identity.ClientVersion = value
	}
	if identity.SessionID == "" {
		identity.SessionID = processSessionID
	}
	return identity
}

func (i ClientIdentity) withDefaults() ClientIdentity {
	defaults := DefaultIdentity()
	setDefault(&i.UserAgent, defaults.UserAgent)
	setDefault(&i.AcceptLanguage, defaults.AcceptLanguage)
	setDefault(&i.ClientVersion, defaults.ClientVersion)
	if i.SessionID == "" {
		i.SessionID = defaults.SessionID
	}
	return i
}

func (i ClientIdentity) baseHeaders() map[string]string {
	return map[string]string{
		headerUserAgent:      i.UserAgent,
		headerAccept:         DefaultAccept,
		headerAcceptLanguage: i.AcceptLanguage,
		headerClientVersion:  i.ClientVersion,
		headerSessionID:      i.SessionID,
	}
}

func (i ClientIdentity) formHeaders() map[string]string {
	headers := i.baseHeaders()
	headers[headerContentType] = contentTypeForm
	return headers
}

func (i ClientIdentity) jsonHeaders() map[string]string {
	headers := i.baseHeaders()
	headers[headerContentType] = contentTypeJSON
	return headers
}

func (i ClientIdentity) authorizedHeaders(token string) map[string]string {
	headers := i.baseHeaders()
	headers[headerAuthorization] = "Bearer " + token
	return headers
}

func (i ClientIdentity) bearerHeaders(token string) map[string]string {
	headers := i.jsonHeaders()
	headers[headerAuthorization] = "Bearer " + token
	return headers
}

func (i ClientIdentity) graphHeaders(token, timeZone string) map[string]string {
	headers := i.baseHeaders()
	headers[headerAuthorization] = "Bearer " + token
	headers[headerPrefer] = `outlook.timezone="` + timeZone + `"`
	return headers
}

func (i ClientIdentity) chatHeaders(skypeToken string) map[string]string {
	headers := i.baseHeaders()
	headers[headerAuthentication] = "skypetoken=" + skypeToken
	return headers
}

func newUUID() string {
	var data [16]byte
	if _, err := rand.Read(data[:]); err != nil {
		return ""
	}
	data[6] = (data[6] & 0x0f) | 0x40
	data[8] = (data[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", data[0:4], data[4:6], data[6:8], data[8:10], data[10:16])
}
