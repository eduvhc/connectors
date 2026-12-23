# Microsoft Teams upstream API

This document describes the Microsoft Teams and Microsoft Graph endpoints used by `tms`. It is a maintainer reference for the upstream surface, not a Microsoft API specification. Endpoint paths, response fields and headers were verified against the signed-in Teams account in December 2026.

`tms` uses the Teams desktop public client ID and the signed-in user's device-code session. The same account's permissions bound every request.

## Contents

- [Authentication](#authentication)
- [Service discovery](#service-discovery)
- [Endpoint reference](#endpoint-reference)
- [Data shapes](#data-shapes)
- [Pagination and retries](#pagination-and-retries)
- [Presence model](#presence-model)
- [Security and privacy](#security-and-privacy)
- [Compatibility notes](#compatibility-notes)

## Authentication

The client ID is Microsoft's Teams desktop client ID:

```text
1fec8e78-bce4-4aaf-ab1b-5451cc387264
```

### Device-code sign-in

1. Request a device code from `https://login.microsoftonline.com/organizations/oauth2/v2.0/devicecode` with the Teams client ID and the `https://api.spaces.skype.com/.default openid profile offline_access` scope.
2. Show the returned URL and code. The user approves it in a browser.
3. Poll `https://login.microsoftonline.com/organizations/oauth2/v2.0/token` with `grant_type=urn:ietf:params:oauth:grant-type:device_code`.
4. Store the returned refresh token. Subsequent token requests use `grant_type=refresh_token` and `scope={resource}/.default openid profile offline_access`.

### Audiences

| Audience | Used for | Request header |
| --- | --- | --- |
| `https://api.spaces.skype.com` | `authz` service discovery and Skype session | `Authorization: Bearer {token}` |
| `https://presence.teams.microsoft.com` | Presence reads, heartbeat and preferred status | `Authorization: Bearer {token}` |
| `https://graph.microsoft.com` | Teams and channels, calendar | `Authorization: Bearer {token}` |
| Regional chat service (`chatService` from `authz`) | Conversations, messages and threads | `Authentication: skypetoken={skypeToken}` |

## Service discovery

`POST https://authsvc.teams.microsoft.com/v1.0/authz` with body `{}` and the `api.spaces.skype.com` bearer token returns:

```json
{
  "tokens": { "skypeToken": "...", "expiresIn": 3600 },
  "region": "emea",
  "regionGtms": {
    "chatService": "https://emea.ng.msg.teams.microsoft.com"
  }
}
```

Read service hosts from `regionGtms`; do not hardcode the region. The Skype session is cached until shortly before `expiresIn`.

## Endpoint reference

### Chat service

All conversation and message calls use `Authentication: skypetoken={skypeToken}` and `Accept: application/json`.

| Operation | Request |
| --- | --- |
| List conversations | `GET {chatService}/v1/users/ME/conversations?view=msnp24Equivalent&pageSize=200&startTime=1` |
| List messages | `GET {chatService}/v1/users/ME/conversations/{conversation}/messages?view=msnp24Equivalent&pageSize={n}&startTime=1` |
| Read a thread | `GET {chatService}/v1/users/ME/conversations/{conversation};messageid={rootId}/messages?...` |

- `{conversation}` is URL-encoded.
- Channel IDs from Graph use the same `19:...@thread.tacv2` form as the chat service.
- Conversation and message pages include `_metadata.backwardLink` for older pages.

### Microsoft Graph

Graph calls use `Authorization: Bearer {graphToken}` and `Accept: application/json`.

| Operation | Request |
| --- | --- |
| List joined teams | `GET https://graph.microsoft.com/v1.0/me/joinedTeams?$select=id,displayName,description` |
| List team channels | `GET https://graph.microsoft.com/v1.0/teams/{teamId}/channels?$select=id,displayName,description,membershipType,webUrl` |
| List calendar events | `GET https://graph.microsoft.com/v1.0/me/calendarView?startDateTime={start}&endDateTime={end}&$select=...&$orderby=start/dateTime&$top={n}` |

- Follow `@odata.nextLink` for teams, channels and calendar events.
- Calendar `$select` includes `body` only when `CalendarOptions.IncludeBody` is set; the default request selects `bodyPreview` only.
- Do not send `$top` to `me/joinedTeams`; it returns HTTP 400.
- Set `Prefer: outlook.timezone="{IANA zone}"` on calendar requests.
- Graph `/me/chats` is not used: the Teams client token does not carry `Chat.Read`. Chat history comes from the chat service instead.

### Presence

`{presenceBase}` is `https://presence.teams.microsoft.com/v1/me`. All calls use the `presence.teams.microsoft.com` bearer token.

| Operation | Request | Body |
| --- | --- | --- |
| Read presence | `GET {presenceBase}/presence` | — |
| Register/heartbeat device | `PUT {presenceBase}/endpoints/` then `POST {presenceBase}/reportmyactivity/` | `{"id":"{endpointId}","activity":"{activity}","availability":"{availability}","deviceType":"Web"}` then `{"endpointId":"{endpointId}","isActive":true}` |
| Set preferred status | `PUT {presenceBase}/forceavailability/` | `{"availability":"{value}","activity":"{value}"}` |
| Clear preferred status | `PUT {presenceBase}/forceavailability/` | empty body |

Send the heartbeat pair on each service tick (about every 30 seconds) to hold a status. Preferred status is an app-level override and is cleared with an empty PUT body.

## Data shapes

### Conversation

```json
{
  "id": "19:...@unq.gbl.spaces",
  "kind": "chat",
  "topic": "Project chat",
  "threadType": "chat",
  "members": ["Name"],
  "lastMessage": {
    "id": "...",
    "sender": "8:orgid:...",
    "senderName": "Name",
    "text": "Message text",
    "time": "2026-01-01T10:00:00Z"
  }
}
```

The upstream payload carries `id`, `type`, `threadProperties`, `memberProperties` and `lastMessage`. `kind` is `chat`, `channel` or `other` based on the conversation ID.

### Message

Upstream fields include `id`, `content` (HTML for `RichText/Html`), `contenttype`, `messagetype`, `imdisplayname`, `from` (string MRI or object), `originalarrivaltime` (number or string), `composetime`, `sequenceId`, `replyCount` when present and, on channels, `rootMessageId`.

The SDK exposes:

| Field | Meaning |
| --- | --- |
| `id` | Message ID |
| `conversationId` | Owning conversation |
| `rootMessageId` | Thread root on channels |
| `sender`, `senderName` | Sender MRI and display name |
| `content`, `text` | Raw HTML and plain-text rendering |
| `time` | RFC 3339 timestamp |
| `replyCount` | Reply count when upstream sends one |
| `contentType`, `messageType`, `sequenceId` | Upstream metadata |

### Calendar event

Fields mapped from Graph: `id`, `subject`, `start` and `end` (`dateTime`, `timeZone`), `organizer` (`name`, `address`), `location`, `online`, `joinUrl`, `isAllDay`, `showAs`, `response`, `webLink`, `bodyPreview` and `body` when requested with `IncludeBody`.

### Person

People lookup maps Graph users to `Person` records:

```json
{
  "mri": "8:orgid:{graph-id}",
  "name": "Display Name",
  "email": "user@example.com",
  "jobTitle": "Engineer",
  "department": "Platform"
}
```

A query is accepted as an MRI, email/UPN or name prefix (`startswith(displayName, ...)`; `$search` is not used because it needs the `ConsistencyLevel: eventual` header and was not verified with this sign-in). Duplicate display names return multiple candidates and never pick one automatically; exact email or MRI disambiguates. `tms people find <query>` exposes the candidates.

### Presence status

`GET /presence` returns `availability`, `activity`, `deviceType`, `calendarData.isOutOfOffice` and `forcedAvailability` (`availability`, `activity`, `expiry`, `publishTime`). The SDK maps these to `PresenceStatus` and derives `outOfOffice` from calendar data, forced status and out-of-office markers.

## Pagination and retries

- **Conversations/messages:** follow `_metadata.backwardLink` until the requested limit or no link remains, or until `StopAtID` is met (sync uses it to fetch only new messages). Results are returned oldest to newest.
- **Graph:** follow `@odata.nextLink` until the requested limit or no link remains.
- **Link safety:** a page link is followed only if its scheme and host equal the configured Graph or chat base, so the bearer token never leaves it. A repeated link or more than 500 pages ends the read with an error.
- **Retries:** GET requests retry transient network failures, HTTP 429 and HTTP 5xx up to three attempts; a cancelled context is never retried. HTTP 401 drops the cached token or `authz` session and retries once. Honour `Retry-After` (seconds or HTTP date) and cap waits at 30 seconds.
- **Pacing:** optional client-side delay and jitter can be configured with `TMS_REQUEST_DELAY` and `TMS_REQUEST_JITTER`.
- **Response cap:** responses over 16 MiB fail with "response too large" instead of being cut.
- **Sender filtering:** `QueryMessages` scans pages until `Limit` messages match the canonical sender MRI, history ends, or `ScanLimit` (default 1,000, max 10,000) is reached. The result reports `Scanned` and `Truncated`. Sender values that arrive as contact URLs are normalised to their `8:...` MRI.

## Presence model

A presence session is a device endpoint plus activity reports:

- `availability` values include `Available`, `Busy`, `Away`, `Offline`.
- `activity` values include `Available`, `Busy`, `Away`, `OffWork`, `InAMeeting`.
- The heartbeat sets the endpoint state and reports it active.
- `forcedAvailability` is the preferred override; setting it changes the displayed status above the device session; an empty PUT clears it.
- Policy (working hours, out-of-office pauses, static states) belongs in the caller through `PresencePolicy` and `PresenceController`.

## Security and privacy

- Access and refresh tokens are stored locally in `token.json` with mode `0600` under `TMS_DATA_DIR`, guarded by `token.lock`. Refresh tokens rotate on redemption and are saved atomically.
- Tokens are never written to logs, metrics or spans. Debug logging redacts `Authorization`, `Authentication` and `Cookie` headers.
- The SDK exposes typed operations only. Teams content operations are fixed GET calls; presence adds the typed heartbeat and preferred-status calls. There is no generic request method and no send, edit, delete, react or mark-read operation.
- Telemetry is a no-op unless an OTLP endpoint is configured; exported spans and metrics contain method, host, status and timing, never message content, URLs, headers or credentials.
- Only data the signed-in user can access is returned.

## Compatibility notes

- The chat service, `authz` and presence endpoints are Teams client APIs rather than a versioned public contract. Keep paths and response parsing in the `teams` package so upstream drift is fixed in one place.
- `tms sync` uses the conversation and message endpoints above and adds no upstream endpoints. Cached reads (`--cached`) make no network calls; the local SQLite cache is an internal detail rather than an upstream contract.
- Microsoft handles refresh-token lifetime, revocation and Conditional Access. If a refresh is rejected, the client returns an auth error and `tms auth status --json` reports `needsLogin: true`; `tms login` starts a new device-code sign-in.
- The Teams client token carries Microsoft's pre-set Teams scopes. Access limits in this project are enforced by the typed SDK surface, not by the token alone.
