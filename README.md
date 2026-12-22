# tms

**Microsoft Teams from your terminal.**

`tms` is a small Go CLI and SDK for Microsoft Teams. Read chats, channels, messages and calendar, check presence, and hold a presence session from your own signed-in account. No Entra app registration, admin setup, browser automation or running Teams desktop app is required.

## Quick start

```bash
brew trust eduvhc/tap
brew install --cask eduvhc/tap/tms
tms login
tms chats --json -n 5
```

`tms login` prints one URL and code; approve it once. Everything after that works without more setup.

## Install

With Homebrew:

```bash
brew trust eduvhc/tap
brew install --cask eduvhc/tap/tms
```

Or with Go:

```bash
go install github.com/eduvhc/tms/cmd/tms@latest
```

Prebuilt archives for macOS and Linux (amd64/arm64) are attached to each [GitHub release](https://github.com/eduvhc/tms/releases). Or run from a checkout:

```bash
go run ./cmd/tms login
```

## Commands

```bash
tms login
tms auth status [--json]
tms chats [--json] [-n 50]
tms channels [--json] [filter]
tms messages [--json] <conversation> [-n 50] [--thread ROOT] [--from PERSON] [--scan-limit 1000]
tms people find <query> [--json]
tms calendar [--json] [--from today] [--days 7] [--timezone ZONE] [--limit 100]
tms presence status [--json]
tms --version
```

- `chats` — recent chats and channels; returns conversation IDs for `messages`.
- `channels` — teams and channels you can access; the optional argument filters by name.
- `messages` — latest messages, oldest to newest, or replies under a channel post with `--thread`; accepts a Teams link as the conversation. Add `--from` with a name, email or MRI to see one person’s messages; duplicate names are refused with the matching people listed.
- `people find` — directory candidates for a name, with email, title and MRI so an ambiguous name can be resolved deterministically.
- `calendar` — events for a window with join links, organizer, location and response fields.
- `presence status` — current availability, activity, out-of-office and preferred status.
- `auth status` — reports sign-in health and each service without printing credentials.

Data goes to stdout and errors to stderr. Add `--json` for stable structured output.

## Agent skills

Agent instructions live in [`skills/tms/SKILL.md`](skills/tms/SKILL.md). They cover chats, channels, calendar, presence and common workflows such as a daily brief and meeting prep.

## Go SDK

```go
import teams "github.com/eduvhc/tms/teams"

client := teams.NewClient(teams.DefaultConfig())
chats, err := client.Chats(ctx, 20)
messages, err := client.Messages(ctx, chats[0].ID, teams.MessageOptions{Limit: 30})
channels, err := client.Channels(ctx)
now := time.Now()
events, err := client.Calendar(ctx, teams.CalendarOptions{From: now, Until: now.AddDate(0, 0, 7)})
```

Presence is a small layer over the same session:

```go
session := client.NewPresenceSession("my-device-id")
state := teams.PresenceState{
	Availability: teams.PresenceAvailable,
	Activity:     teams.ActivityAvailable,
}
if err := session.Heartbeat(ctx, state); err != nil {
	return err
}
current, err := client.Presence(ctx)
```

`Heartbeat` registers a device endpoint and reports it active; call it on the service tick (about every 30 seconds) to hold the status. `PresenceController` with a `PresencePolicy` separates scheduling policy from transport. `StaticPresencePolicy` is included for a fixed status.

## Saved sign-in from secrets

For declarations and containers, pass a saved sign-in instead of running `tms login` there. Copy `token.json` from the machine that signed in, or use its contents, into a secret:

```yaml
services:
  app:
    environment:
      TMS_DATA_DIR: /data
      TMS_CREDENTIALS: /run/secrets/tms_credentials
    volumes:
      - /var/lib/tms:/data
    secrets:
      - tms_credentials

secrets:
  tms_credentials:
    file: ./tms_credentials.json
```

`TMS_CREDENTIALS` holds the saved JSON, a bare refresh token, or a path to a file with either. On an empty `TMS_DATA_DIR` it is seeded once as `token.json` (`0600`); later runs use and rotate that local file. An existing valid `token.json` wins over the seed. Keep one active machine per saved sign-in, or copy the rotated `token.json` before moving it.

## Renewal, identity and tuning

Sign-in renews lazily on use. Per-service access tokens and the `authz` session are cached with expiry; a refresh saves the rotated refresh token atomically under `token.lock`. There is no daemon, cron or background polling. If the sign-in is revoked or expires, `tms auth status --json` reports `needsLogin: true`; run `tms login` again.

The client sends a Windows Teams desktop identity on every call. Defaults live in `teams/identity.go`: User-Agent, `Accept-Language`, Teams client version and a per-process session id. Override them with `TMS_USER_AGENT`, `TMS_ACCEPT_LANGUAGE`, `TMS_CLIENT_VERSION` and `TMS_SESSION_ID`. Every request gets an `x-ms-correlation-id`, cookies are kept in a jar, and HTTP/2 and connection reuse come from the default transport.

Optional knobs:

- `TMS_REQUEST_DELAY=150ms` and `TMS_REQUEST_JITTER=150ms` add pacing before requests; both default to off.
- `TMS_DEBUG_HTTP=true` logs request method, URL and redacted headers to stderr.
- `TMS_DATA_DIR` overrides the state directory (default `~/.local/state/tms` or `/data` in a container).
- `TMS_TIMEZONE` sets the default calendar timezone.

## Telemetry

The CLI emits OpenTelemetry traces and metrics when a standard OTLP endpoint is configured. With no endpoint it is a no-op: nothing is sent or logged.

```bash
export OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318
export OTEL_SERVICE_NAME=tms
```

It emits HTTP spans plus `tms.client.requests` and `tms.client.request.duration`, labelled by HTTP method, server host and status. No message content, URLs, headers or credentials are included. Standard `OTEL_*` settings are honoured; `OTEL_SDK_DISABLED=true` disables export. SDK users call `teams.InitTelemetry` before creating a client and `Shutdown` when done; the CLI already does this.

## Architecture

| Path | Layer |
| --- | --- |
| `teams/identity.go`, `teams/defaults.go`, `teams/config.go` | Profile and configuration |
| `teams/session.go`, `teams/auth.go`, `teams/transport.go`, `teams/token_store.go` | Kernel: session, auth, HTTP transport, token store |
| `teams/login.go` | Device-code onboarding |
| `teams/chat.go`, `teams/graph.go` | Teams chat and Microsoft Graph adapters |
| `teams/presence_types.go`, `teams/presence.go`, `teams/presence_controller.go` | Presence types, transport and policy controller |
| `teams/client.go`, `teams/models.go` | Public SDK and models |
| `teams/telemetry.go` | OpenTelemetry layer |
| `internal/cli/` | Command app, one file per command; `App` accepts its writers and client |
| `cmd/tms/main.go` | Tiny entry point that calls `cli.Main` |

Team content operations are fixed GET calls; presence adds typed heartbeat and preferred-status calls. People lookup uses Microsoft Graph `/users`; `--from` filters messages on the canonical sender MRI. There is no generic request method and no send, edit, delete, react or mark-read operation.

## Releasing

```bash
git tag -a v0.4.0 -m "v0.4.0"
git push origin v0.4.0
```

A tag runs tests and GoReleaser through [`.github/workflows/release.yml`](.github/workflows/release.yml), publishing archives, checksums, notes and the Homebrew cask. `tms --version` reports the tagged version.

## Development

```bash
go test ./...
go vet ./...
```

The public SDK is the `teams` package (`github.com/eduvhc/tms/teams`), the command app is `internal/cli` behind a small `Backend` interface, and `cmd/tms/main.go` stays small. API endpoint notes are in [`docs/upstream-api.md`](docs/upstream-api.md). This is an unofficial project, not affiliated with Microsoft; use it only with accounts you are authorized to use and in line with your organization's policies.
