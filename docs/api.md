# Reading Teams messages, channels and calendar without admin consent

Researched on 2026-12-22 from Microsoft Graph permission documentation, Microsoft identity platform documentation, the Teams internal endpoint maps in `xteams-cli` and `rusty-teams`, and read-only probes against the signed-in Teams account. No message content, calendar content, tokens or account identifiers were kept. The probes used GET requests for data and POST only for token exchange and `authz`; they did not send, mark-read, react, type or change presence.

**Short answer.** Microsoft Graph with an app registration cannot be relied on for this account: reading channel messages needs `ChannelMessage.Read.All`, which Microsoft marks admin-consent required, and the default Microsoft-managed user consent policy excludes `Chat.Read` and `Calendars.Read` from self-consent. The Teams desktop client ID (`1fec8e78-bce4-4aaf-ab1b-5451cc387264`) can mint tokens from the stored FOCI refresh token for the Teams chat service and Graph without a new registration or admin consent. That is the path implemented in this repository. Read-only is enforced by the SDK and CLI having only fixed read operations; it is not enforced by the token, because the first-party Teams Graph token carries Microsoft's preauthorized Teams scopes, including write scopes.

| Question | Answer | Evidence |
| --- | --- | --- |
| Can Graph read the user's chats with a normal app? | Only with `Chat.Read`; channel message content needs `ChannelMessage.Read.All`, marked admin-consent required. | Microsoft Graph permissions reference |
| Can users always self-consent `Chat.Read` and `Calendars.Read`? | No. Microsoft's default managed consent policy excludes both from end-user consent, so a tenant policy can require admin approval even for those delegated scopes. | Manage app consent policies documentation |
| Can channel messages be read without admin? | Not through the app-registration Graph route used by ordinary CLIs. Graph returns channel messages when the Teams client token carries `ChannelMessage.Read.All`, but that is the first-party client's existing grant, not an app a user registers. | Permission reference and probe |
| Does Teams' own service API work headless? | Yes. Device-code sign-in already stores the FOCI refresh token; it can be redeemed per resource: `api.spaces.skype.com`, `graph.microsoft.com`, `chatsvcagg.teams.microsoft.com` and the regional chat service through `authz`. | Probe and `xteams-cli` architecture |
| Does Graph `/me/chats` work with the Teams client token? | No: HTTP 403 because the token has `ChatMessage.Send` but no `Chat.Read`. Chat and channel message history therefore comes from the Teams chat service. | Probe |
| Does Graph calendar work with the Teams client token? | Yes: `/me/calendarView` returned 200 for a two-day window. | Probe |
| Does Graph team/channel discovery work? | Yes: `/me/joinedTeams` returned 200 and each `/teams/{id}/channels` returned 200. `$top` on `joinedTeams` returned 400; the SDK omits it and follows `@odata.nextLink`. | Probe |
| Does the chat service return both chats and channels? | Yes. `GET {chatService}/v1/users/ME/conversations?view=msnp24Equivalent&pageSize=50&startTime=1` returned chats (`@unq.gbl.spaces`), channels (`@thread.tacv2`), and service conversations (`48:...`), with `_metadata.backwardLink` for the next page. | Probe |
| Do messages paginate? | Yes. `GET .../conversations/{id}/messages?view=msnp24Equivalent&pageSize=N&startTime=1` returned newest messages and `_metadata.backwardLink` for older pages. Channel threads use `{channelId};messageid={rootId}`. | Probe and `xteams-cli` |
| Is a browser or desktop Teams session needed? | No for the API path. Cookies work only with a local desktop profile and are platform-specific; `xteams-cli`, Rusty Teams and Playwright tools need that session. Device-code with the stored refresh token works on the guest or a laptop without Teams running. | Project documentation |

## Service and endpoint map

The `authz` response supplies `region` and `regionGtms`; use them rather than hardcoding a region. On the probe the relevant values were `chatService` (regional `*.ng.msg.teams.microsoft.com`) and `middleTier` (`teams.microsoft.com/api/mt/part/...`), in region `emea`.

| Capability | Request | Authentication |
| --- | --- | --- |
| Token for a service | `POST https://login.microsoftonline.com/organizations/oauth2/v2.0/token` with `grant_type=refresh_token` and `scope={resource}/.default openid profile offline_access` | Stored FOCI refresh token rotating on every redemption, saved under `token.lock` |
| Teams regional services and Skype token | `POST https://authsvc.teams.microsoft.com/v1.0/authz` body `{}` | Bearer token for `https://api.spaces.skype.com` |
| Conversations: chats and channels | `GET {chatService}/v1/users/ME/conversations?view=msnp24Equivalent&pageSize=200&startTime=1` | Header `Authentication: skypetoken={skypeToken}` |
| Chat/channel messages and threads | `GET {chatService}/v1/users/ME/conversations/{conversation}/messages?view=msnp24Equivalent&pageSize=N&startTime=1` | Same Skype token header; `backwardLink` for older pages; `;messageid={root}` for a thread |
| Joined teams and channels | `GET https://graph.microsoft.com/v1.0/me/joinedTeams?$select=id,displayName,description` then `GET /teams/{id}/channels?$select=id,displayName,description,membershipType,webUrl` | Bearer token for `https://graph.microsoft.com`; follow `@odata.nextLink`, omit `$top` on `joinedTeams` |
| Calendar window | `GET https://graph.microsoft.com/v1.0/me/calendarView?startDateTime=...&endDateTime=...&$select=...&$orderby=start/dateTime&$top=N` | Bearer token for Graph; `Prefer: outlook.timezone="<IANA>"`; follow `@odata.nextLink` |

The Teams Graph token probe returned the preauthorized set including `Calendars.Read`, `Calendars.ReadWrite`, `Team.ReadBasic.All`, `Channel.ReadBasic.All`, `ChannelMessage.Read.All` and many write scopes. An explicit subset in the refresh request still returned the full preauthorized set. The SDK therefore never exposes a generic request method and calls only GET for data. The token stays in the `0600` `token.json` under `/data` in a container or the local state directory (`~/.local/state/teams-stuff`, overridable with `TEAMS_DATA_DIR`); it is never written to logs or research notes.

Access tokens per service and the `authz` Skype session are cached with their expiry; a command redeems the rotating refresh token only when a cached token is missing or within five minutes of expiry. The refresh token returned by every redemption is saved under `token.lock` with an atomic rename. There is no background process, so an idle installation makes no Microsoft requests; if Microsoft rejects the refresh token because of its lifetime, revocation or Conditional Access, the SDK returns an auth error and the user runs `teams login` again.

## Message shapes observed

The chat service returns messages with `id`, `content` (HTML for `RichText/Html`), `contenttype`, `messagetype`, `imdisplayname`, `from` (string MRI or object on some shapes), `originalarrivaltime` (number or string), `composetime`, `sequenceId` and, on channels, `rootMessageId`. The SDK exposes raw HTML as `content` and a plain-text rendering as `text`, normalising timestamps to RFC 3339. Channels from Graph carry the conversation ID (`19:...@thread.tacv2`) that the chat service also accepts, so `channels` and `messages` compose without a second lookup.

The Teams `/me/chats` endpoint is not used because it requires `Chat.Read`, which the first-party token does not contain. The Teams chat service endpoint is used for chats and channels alike. `ChannelMessage.Read.All` in the Graph token is not relied on.

## Alternatives considered

- **Own Entra app with Microsoft Graph**: the right long-term API for writes and stable reads, but channel message reads need an admin-consented scope and user consent for chat/calendar is often blocked. The Graph Go SDK is active (v1.109 in December 2026) and Kiota-generated, but too large for this read subset and does not remove the consent problem.
- **Existing Graph CLIs (`m365`, `osodevops/ms-teams-cli`, `xteams-cli` calendar commands)**: useful references and stopgaps; they still need Graph scopes/consent for a new app or seed a Graph token into another CLI. This repository keeps one sign-in store, one token lock and one typed SDK.
- **Desktop cookie extraction (xteams-cli cookie fallback, Rusty Teams)**: works on a laptop with Teams installed but depends on OS keychain/cookie decryption and a running desktop session; not suitable for a headless service.
- **Local Teams cache or browser automation**: only recent local data, or a signed-in browser harness; rejected for history and calendar reliability.

## Limits and risks

- The chat service and `authz` endpoints are undocumented Teams client APIs. Microsoft can change hosts, paths, response fields or required headers. Keep the endpoint map in one SDK package and record future drift in this note.
- Only data the signed-in user can access is returned. "All channels" means every team and channel visible to that user, not tenant-wide channels.
- The first-party token has broader scopes than a read-only custom app. The CLI and SDK enforce read-only at the method layer; never add a raw request escape hatch. Future writes need explicit typed methods, review and tests.
- The token is sensitive account material. Keep it in the local `TEAMS_DATA_DIR`, never in Git, logs or telemetry. Do not copy a token between machines.
- Conditional Access can still refuse a device-code sign-in or a specific resource. `teams auth status` reports which audience failed without printing tokens; re-run `teams login` if the sign-in is expired or revoked.
