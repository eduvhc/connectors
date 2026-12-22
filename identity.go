package teams

import "os"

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
	headerRetryAfter     = "Retry-After"

	contentTypeJSON = "application/json"
	contentTypeForm = "application/x-www-form-urlencoded"
)

type ClientIdentity struct {
	UserAgent      string
	AcceptLanguage string
	ClientVersion  string
}

func DefaultIdentity() ClientIdentity {
	identity := ClientIdentity{
		UserAgent:      DefaultUserAgent,
		AcceptLanguage: DefaultAcceptLanguage,
		ClientVersion:  DefaultClientVersion,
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
	return identity
}

func (i ClientIdentity) withDefaults() ClientIdentity {
	defaults := DefaultIdentity()
	setDefault(&i.UserAgent, defaults.UserAgent)
	setDefault(&i.AcceptLanguage, defaults.AcceptLanguage)
	setDefault(&i.ClientVersion, defaults.ClientVersion)
	return i
}

func (i ClientIdentity) baseHeaders() map[string]string {
	return map[string]string{
		headerUserAgent:      i.UserAgent,
		headerAccept:         DefaultAccept,
		headerAcceptLanguage: i.AcceptLanguage,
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
	headers[headerClientVersion] = i.ClientVersion
	return headers
}
