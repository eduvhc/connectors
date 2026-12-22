# teams-stuff

A small Go SDK and CLI for Microsoft Teams using your own account. Read chats, channels, messages, threads and calendar, and hold or override presence, from a terminal or from Go, with no Entra app registration, admin consent, browser automation or running Teams desktop app.

It signs in with Microsoft's device-code flow through the Teams desktop client ID, stores the refresh token locally with mode `0600`, and mints per-service tokens from it. Chats, messages and threads come from the Teams chat service; channels and calendar come from Microsoft Graph with the Teams client's existing grant. The endpoint map and permission findings are in [docs/api.md](docs/api.md).

## Quick start

```bash
brew trust eduvhc/tap
brew install --cask eduvhc/tap/teams-stuff
teams login
teams chats --json -n 5
```

`teams login` prints one URL and code; approve it once. Everything after that works without more setup.

## Install

With Homebrew:

```bash
brew trust eduvhc/tap
brew install --cask eduvhc/tap/teams-stuff
```

Homebrew asks for `brew trust` once before loading a cask from a new tap.

Prebuilt binaries for macOS and Linux (amd64/arm64) are attached to each [GitHub release](https://github.com/eduvhc/teams-stuff/releases). Download the archive for your OS, extract it, and put `teams` on your `PATH`.

Or install with Go:

```bash
go install github.com/eduvhc/teams-stuff/cmd/teams@latest
```

Or from a checkout:

```bash
go run ./cmd/teams login
```

## Releasing

Release a version by creating and pushing a tag:

```bash
git tag -a v0.1.0 -m "v0.1.0"
git push origin v0.1.0
```

The tag runs `go test ./...` and GoReleaser through [`.github/workflows/release.yml`](.github/workflows/release.yml), publishing archives, checksums and notes to GitHub Releases. `teams --version` reports the tagged version.

## Authentication and automatic renewal

`teams login` runs Microsoft's device-code flow once: open the printed URL, enter the code and approve with the Teams account. It stores a FOCI refresh token in `token.json` with mode `0600`.

After that, every command renews itself lazily:

- Per-service access tokens (Teams spaces and Graph) and the `authz` Skype session/region are cached with their expiry. A command uses the cache while the token has more than five minutes left; it contacts Microsoft only when a token is missing or about to expire.
- A refresh redeems the refresh token for that one service, saves the rotated refresh token atomically and reuses the new access token. There is no daemon, cron, startup ping, heartbeat or background polling: when you are not running `teams`, it makes zero requests.
- Returning after a week is fine: the next command refreshes once if the hour-long access token expired and continues without a new login.
- Concurrent commands are serialized by `token.lock`, so two processes do not redeem the same rotating refresh token or lose a rotation.
- Microsoft controls the refresh token's own lifetime and any Conditional Access sign-in frequency or revocation. While it remains valid, renewal is silent. If Microsoft rejects it, the command exits with a clear error and `teams auth status --json` reports `"needsLogin": true`; run `teams login` once more to approve a new code.
- Calendar commands talk only to Graph (plus the token endpoint when its token expires); chat/channel commands reuse the cached `authz` session so they do not call the Teams service for discovery on every invocation.

For AI agents, read commands never prompt. Use `--json` on `chats`, `channels`, `messages`, `calendar` and `auth status`; data goes to stdout, errors to stderr. `auth status --json` includes `signedIn`, `needsLogin` and `renewsAutomatically`, so an agent can tell whether to call `teams login` interactively or just continue. Set `TEAMS_DATA_DIR` to isolate an agent's sign-in store. See [skills/teams-stuff/SKILL.md](skills/teams-stuff/SKILL.md) for the agent playbook.

## CLI

```bash
teams login
teams auth status
teams chats -n 20
teams channels [filter]
teams messages <conversation> -n 30 [--thread ROOT]
teams calendar [--from today] [--days 7] [--timezone Europe/Lisbon] [--limit 100]
teams presence status
```

Add `--json` to any read command for structured output. Conversation IDs come from `teams chats` and `teams channels`; `teams messages` also accepts a Teams deep link. `teams auth status` checks the cached sign-in and reports the discovered region and chat service without printing tokens, making network calls only when the cache needs renewal.

State lives in `~/.local/state/teams-stuff` on a workstation, or `/data` in a container; `TEAMS_DATA_DIR` overrides it. `TEAMS_TIMEZONE` sets the default calendar time zone. Do not copy a token between machines.

## Saved sign-in from secrets

For declarations and containers, pass a saved sign-in instead of running `teams login` there. Copy `token.json` from the machine that signed in, or use its contents, into a secret and point `TEAMS_DATA_DIR` at a persistent directory:

```yaml
services:
  app:
    environment:
      TEAMS_DATA_DIR: /data
      TEAMS_CREDENTIALS: /run/secrets/teams_credentials
    volumes:
      - /var/lib/teams-stuff:/data
    secrets:
      - teams_credentials

secrets:
  teams_credentials:
    file: ./teams_credentials.json
```

`TEAMS_CREDENTIALS` holds the saved JSON, a bare refresh token, or a path to a file with either. When it is a path, it is read once and the result is seeded into an empty `TEAMS_DATA_DIR` as `token.json` with mode `0600`; later runs use and rotate that local file. An existing valid `token.json` always wins over the seed, so remove it to re-seed from a new secret. Keep one active machine per saved sign-in, or copy the rotated `token.json` before moving the sign-in to another machine.

## SDK

```go
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	teams "github.com/eduvhc/teams-stuff"
)

func main() {
	ctx := context.Background()
	client := teams.NewClient(teams.DefaultConfig())
	if err := client.Session().Login(ctx, os.Stdout); err != nil {
		panic(err)
	}
	chats, err := client.Chats(ctx, 20)
	if err != nil {
		panic(err)
	}
	for _, chat := range chats {
		fmt.Println(chat.ID, chat.Topic)
	}
	channels, err := client.Channels(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Println(len(channels), "channels")
	messages, err := client.Messages(ctx, chats[0].ID, teams.MessageOptions{Limit: 30})
	if err != nil {
		panic(err)
	}
	fmt.Println(len(messages), "messages")
	now := time.Now()
	events, err := client.Calendar(ctx, teams.CalendarOptions{From: now, Until: now.AddDate(0, 0, 7)})
	if err != nil {
		panic(err)
	}
	fmt.Println(len(events), "events")
}
```

Teams content is read-only by construction: chat, channel, message and calendar calls are fixed GET operations, with no generic request method and no send, edit, delete, react or mark-read operation. Presence adds only the typed device heartbeat and preferred-status override calls. That matters because the first-party Teams token carries broader pre-authorized scopes than a dedicated app.

Only data the signed-in account can access is returned. The chat and `authz` services are undocumented Teams client APIs and can change without notice; `teams auth status` and clear errors show when Microsoft changes paths. Conditional Access can still refuse device-code sign-in or a particular service.

## Presence

Presence is a small layer over the same session and token store, so a service can hold a status without duplicating auth or HTTP code:

```go
client := teams.NewClient(teams.DefaultConfig())
session := client.NewPresenceSession("my-device-id")

state := teams.PresenceState{
	Availability: teams.PresenceAvailable,
	Activity:     teams.ActivityAvailable,
}
if err := session.Heartbeat(ctx, state); err != nil {
	return err
}

current, err := client.Presence(ctx)
if err != nil {
	return err
}

preferred := teams.PresenceState{Availability: teams.PresenceAway, Activity: teams.ActivityAway}
if err := client.SetPreferredPresence(ctx, preferred); err != nil {
	return err
}
if err := client.ClearPreferredPresence(ctx); err != nil {
	return err
}
```

- `PresenceSession.Heartbeat` registers the device endpoint and reports it active. Call it on the service's normal tick (about every 30 seconds) to hold the status.
- `Client.Presence` reads the current availability, activity, preferred override and out-of-office flag.
- `SetPreferredPresence` / `ClearPreferredPresence` set or clear the app-level override such as Away or Offline. Clearing sends an empty PUT body.
- Keep scheduling policy outside the SDK through `PresencePolicy`: implement `Decide(ctx, current, now)` returning a `PresenceAction` with the heartbeat state, preferred override or clear flag, and call `PresenceController.Step` on each tick. `StaticPresencePolicy` is the built-in static plugin; working-hours or my-schedule policies are normal alternatives.

The homelab presence service can move from its own HTTP code to `PresenceController` and `PresenceSession` while keeping its working-hours policy, health checks and telemetry in the service. `teams presence status` gives the same read from the CLI.

## Client identity, pacing and diagnostics

The client sends the same Windows Teams desktop identity on every call. Defaults live in `identity.go`: User-Agent, `Accept-Language`, Teams client version and a per-process session id. Override them with `TEAMS_USER_AGENT`, `TEAMS_ACCEPT_LANGUAGE`, `TEAMS_CLIENT_VERSION` and `TEAMS_SESSION_ID`. Every request gets its own `x-ms-correlation-id`, cookies are kept in a jar, and HTTP/2 and connection reuse come from the default transport.

Optional knobs:

- `TEAMS_REQUEST_DELAY=150ms` and `TEAMS_REQUEST_JITTER=150ms` add pacing before requests; both default to off.
- `TEAMS_DEBUG_HTTP=true` logs each request method, URL and redacted headers to stderr. Authorization, authentication and cookie values are replaced with `<redacted>`.

## Telemetry

The CLI emits OpenTelemetry traces and metrics by default as a layer over the core session. No configuration is needed: if no collector endpoint is present the telemetry layer is a no-op and nothing is sent or logged.

Set any standard OTLP HTTP variable to export:

```bash
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
export OTEL_SERVICE_NAME=teams-stuff
```

Standard `OTEL_EXPORTER_OTLP_*`, `OTEL_SERVICE_NAME` and `OTEL_RESOURCE_ATTRIBUTES` settings are honoured; `OTEL_SDK_DISABLED=true` turns export off. The CLI flushes and shuts down export before exit.

It emits HTTP spans and two metrics:

- `teams.client.requests` — count by HTTP method, server host and status code
- `teams.client.request.duration` — seconds by HTTP method and server host

No message content, URLs, headers or credentials are included in spans or metrics. SDK users call `teams.InitTelemetry` before creating a client and `Shutdown` when done; the CLI already does this.

## Architecture

The package is layered around a small core:

| File | Layer |
| --- | --- |
| `identity.go`, `defaults.go`, `config.go` | Profile and configuration: headers, identity, limits, timeouts, environment |
| `session.go`, `auth.go`, `transport.go`, `token_store.go` | Kernel split by responsibility: session wiring, auth flows, HTTP transport, token store and locking |
| `login.go` | Onboarding: device-code sign-in |
| `chat.go`, `graph.go` | Protocol adapters for Teams chat endpoints and Microsoft Graph |
| `presence_types.go`, `presence.go`, `presence_controller.go` | Presence types, transport, device session and policy/plugin controller |
| `client.go`, `models.go` | Public SDK surface and data models |
| `telemetry.go` | Optional OpenTelemetry observability layer |
| `cmd/teams/` | CLI layer over the SDK, one file per command |

Each layer depends inward on the session; adding a protocol adapter or transport does not change the CLI commands. The CLI only calls `InitTelemetry` once in `main`.

## Development

```bash
go test ./...
```

No secrets or token files belong in this repository.
