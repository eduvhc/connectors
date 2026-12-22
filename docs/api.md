# Teams API notes

The SDK signs in as the user through the Teams desktop client's device-code flow and uses the Teams desktop client ID (`1fec8e78-bce4-4aaf-ab1b-5451cc387264`). Assume the signed-in account can read its own chats, channels, messages, threads and calendar. The endpoints below are the ones the SDK uses; no app registration or extra setup is involved.

## Sign-in and tokens

| Step | Request | Authentication |
| --- | --- | --- |
| Device-code sign-in | `POST https://login.microsoftonline.com/organizations/oauth2/v2.0/devicecode` then token endpoint with the device code | Teams client ID |
| Token for a service | `POST https://login.microsoftonline.com/organizations/oauth2/v2.0/token` with `grant_type=refresh_token` and `scope={resource}/.default openid profile offline_access`, for `api.spaces.skype.com`, `presence.teams.microsoft.com` and `graph.microsoft.com` | Rotating FOCI refresh token stored in `token.json` |
| Teams regional services and Skype token | `POST https://authsvc.teams.microsoft.com/v1.0/authz` body `{}` | Bearer token for `https://api.spaces.skype.com` |

The SDK stores the refresh token, per-service access tokens and the cached `authz` Skype session in `token.json` mode `0600`, guarded by `token.lock`. A token is reused until five minutes before expiry. Refresh tokens rotate on every redemption and the new value is saved atomically. There is no background process; commands contact Microsoft only when a cached token needs renewing. If Microsoft rejects the refresh token, the SDK returns an auth error and the user runs `teams login` once.

## Service and endpoint map

The `authz` response supplies `region` and `regionGtms`; the SDK reads `chatService` from it rather than hardcoding a region. Observed values are a regional `*.ng.msg.teams.microsoft.com` host in `emea` and other regions.

| Capability | Request | Authentication |
| --- | --- | --- |
| Token refresh | Token endpoint with `{resource}/.default openid profile offline_access` | Rotating FOCI refresh token |
| Conversations: chats and channels | `GET {chatService}/v1/users/ME/conversations?view=msnp24Equivalent&pageSize=200&startTime=1` | Header `Authentication: skypetoken={skypeToken}` |
| Chat/channel messages and threads | `GET {chatService}/v1/users/ME/conversations/{conversation}/messages?view=msnp24Equivalent&pageSize=N&startTime=1` | Same Skype token header; `_metadata.backwardLink` for older pages; `{channelId};messageid={rootId}` for a thread |
| Joined teams and channels | `GET https://graph.microsoft.com/v1.0/me/joinedTeams?$select=id,displayName,description` then `GET /teams/{id}/channels?$select=id,displayName,description,membershipType,webUrl` | Bearer token for `https://graph.microsoft.com`; follow `@odata.nextLink`, omit `$top` on `joinedTeams` |
| Calendar window | `GET https://graph.microsoft.com/v1.0/me/calendarView?startDateTime=...&endDateTime=...&$select=...&$orderby=start/dateTime&$top=N` | Bearer token for Graph; `Prefer: outlook.timezone="<IANA>"`; follow `@odata.nextLink` |
| Current presence | `GET {presenceBase}/presence` | Bearer token for `https://presence.teams.microsoft.com`; `presenceBase` is `https://presence.teams.microsoft.com/v1/me` |
| Presence heartbeat | `PUT {presenceBase}/endpoints/` body `{id,activity,availability,deviceType}` then `POST {presenceBase}/reportmyactivity/` body `{endpointId,isActive:true}` | Same presence bearer token; call about every 30 seconds to hold the status |
| Preferred presence override | `PUT {presenceBase}/forceavailability/` body `{availability,activity?}`; an empty body clears the override | Same presence bearer token |

Graph `/me/chats` is not used because the Teams client token does not carry `Chat.Read`; chat and channel history comes from the Teams chat service. Channels discovered through Graph carry the `19:...@thread.tacv2` conversation ID that the chat service accepts, so `channels` and `messages` compose directly.

## Message shapes observed

The chat service returns messages with `id`, `content` (HTML for `RichText/Html`), `contenttype`, `messagetype`, `imdisplayname`, `from` (string MRI or object), `originalarrivaltime` (number or string), `composetime`, `sequenceId` and, on channels, `rootMessageId`. The SDK exposes raw HTML as `content` and a plain-text rendering as `text`, normalising timestamps to RFC 3339. Conversation pages carry `_metadata.backwardLink`; message pages carry `_metadata.backwardLink`.

## Presence shapes observed

`GET /presence` returns `availability`, `activity`, `deviceType`, `calendarData.isOutOfOffice` and `forcedAvailability` with `availability`, `activity`, `expiry` and `publishTime`. The SDK exposes those as `PresenceStatus` with a derived `outOfOffice` flag. A heartbeat registers one device endpoint and reports it active; preferred availability (`Away`, `Offline` and related values) is an app-level override applied on top of the device session.

## Implementation notes

- Teams content calls (chats, channels, messages and calendar) are fixed GET operations. The presence layer adds typed PUT/POST methods only for the device heartbeat and the preferred override; the SDK exposes no generic request method and no send, edit, delete, react or mark-read operation. The Graph token carries the Teams client's broader pre-set scopes, so the write boundary is enforced by the API surface, not by the token.
- Only data the signed-in user can access is returned.
- The chat and `authz` endpoints are undocumented Teams client APIs. Keep the endpoint map in one package so URL or response drift is fixed in one place.
- Tokens are local account material: keep them in `TEAMS_DATA_DIR`, never in Git, logs or telemetry. Do not copy a token between machines.
- Conditional Access can refuse device-code sign-in or a particular service. `teams auth status` reports which audience failed without printing tokens; run `teams login` again if the sign-in is expired or revoked.
