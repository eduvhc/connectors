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
tms chats [--json] [-n 50] [--cached]
tms channels [--json] [filter]
tms messages [--json] <conversation> [-n 50] [--thread ROOT] [--from PERSON] [--scan-limit 1000] [--cached]
tms people find <query> [--json] [--cached]
tms calendar [--json] [--from today] [--days 7] [--timezone ZONE] [--limit 100]
tms presence status [--json]
tms sync [--json] [--conversation ID] [--limit 25] [--messages 50]
tms cache status [--json]
tms cache clear [--conversation ID] [--json]
tms update [--check] [--json]
tms --version
```

- `chats` — recent chats; returns conversation IDs for `messages`. Add `--cached` to read the local cache instead of Teams.
- `channels` — teams and channels you can access; the optional argument filters by name.
- `messages` — latest messages, oldest to newest, or replies under a channel post with `--thread`; accepts a Teams link as the conversation. Add `--from` with a name, email or MRI to see one person’s messages; duplicate names are refused with the matching people listed. `--cached` reads local cache only and resolves `--from` from cached people or an explicit MRI.
- `people find` — directory candidates for a name, with email, title and MRI so an ambiguous name can be resolved deterministically. `--cached` searches cached senders only.
- `calendar` — events for a window with join links, organizer, location and response fields.
- `presence status` — current availability, activity, out-of-office and preferred status.
- `auth status` — reports sign-in health and each service without printing credentials.
- `sync` — explicitly copies recent conversations, messages and sender names into the local cache using read-only Teams calls. `--conversation` narrows to one chat or channel link/ID; `--limit` and `--messages` bound the work. A failed conversation is reported without stopping the rest, and the command exits 1 when any conversation failed.
- `cache status` — shows the cache file path and row counts.
- `cache clear` — deletes all cached rows, or one conversation’s rows and metadata, then compacts the database.
- `update` — checks the latest GitHub release and updates a direct install in place after verifying its SHA-256 checksum. `--check` only reports availability for any build. Homebrew installs stay under Homebrew, and development builds are refused when applying an update.

Data goes to stdout and errors to stderr. Add `--json` for stable structured output.

## Updating

Release archives and `go install` binaries can update themselves:

```bash
tms update --check
tms update
tms update --json
```

`tms update` resolves the latest published GitHub release, compares semantic versions, downloads the archive for the current OS/architecture and its checksums manifest, verifies SHA-256, extracts the binary and replaces the executable atomically. Failed checks or downloads leave the current binary untouched.

- `--check` reports `currentVersion`, `latestVersion`, `updateAvailable`, `installMethod`, `devBuild` and `updateCommand` when relevant, without downloading or replacing anything.
- Homebrew installs (`Caskroom`/`Cellar`) are not overwritten; use `brew upgrade --cask eduvhc/tap/tms`. `tms update --check` reports availability with `installMethod: "homebrew"` and `updateCommand`, and `tms update --json` returns that structured refusal with exit 1.
- Development builds (`tms --version` prints `dev`) can use `--check` to see the latest release (`devBuild: true`); `tms update` refuses so a checkout or `go run` binary is never replaced.
- Updates run only when `tms update` is invoked. No command checks or installs updates in the background, and update requests need no Teams sign-in.

## Local cache

Reads are remote by default and never write the cache. The cache is opt-in: run `tms sync` explicitly, then use `--cached` for offline or local reads.

```bash
tms sync --json
tms chats --cached --json -n 20
tms messages --cached --json <conversation> --from "Rui" -n 30
tms people find "Rui" --cached --json
```

The cache is SQLite at `TMS_CACHE_DIR/cache.db`, or `<data dir>/cache/cache.db` by default (`~/.local/state/tms/cache/cache.db`). It stores chat/channel metadata, messages, people extracted from message senders and per-conversation sync state; internal notification threads are skipped. Attachments and photos are not cached yet.

- Sync upserts messages and conversations by ID, so repeated runs are safe and edited messages replace cached rows.
- `--cached` performs no network or sign-in calls. `messages --cached --from` can use a name/email resolved from cached senders or an MRI directly; cached results are whatever was synced, so `--scan-limit` does not apply.
- `cache status` opens the cache read/write and reports zero counts when it is empty. `cache clear` deletes rows, runs `VACUUM` and truncates the WAL; it is the way to remove cached content from disk.
- The cache directory is created `0700` and the database `0600`. Cache content is never logged, exported through telemetry or sent anywhere else.

## Agent skills

Agent instructions live in [`skills/tms/SKILL.md`](skills/tms/SKILL.md). They cover chats, channels, calendar, presence, local cache sync and common workflows such as a daily brief and meeting prep.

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
- `TMS_CACHE_DIR` overrides the cache directory (default `<data dir>/cache`).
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
| `teams/chat.go`, `teams/graph.go`, `teams/people.go` | Teams chat, Microsoft Graph and people adapters |
| `teams/presence_types.go`, `teams/presence.go`, `teams/presence_controller.go` | Presence types, transport and policy controller |
| `teams/client.go`, `teams/models.go` | Public SDK and models |
| `teams/telemetry.go` | OpenTelemetry layer |
| `internal/app/` | Kernel use cases and ports (`Source`, `Store`): sync, cached reads, people resolution, cache status/clear |
| `internal/cache/sqlite/` | SQLite adapter behind `app.Store`, versioned migrations and WAL |
| `internal/update/` | Self-update kernel: release lookup, checksum/archive verification, atomic replacement and install-method detection |
| `internal/cli/` | Presentation adapter: command app, one file per command; `App` accepts writers, source, store and updater |
| `cmd/tms/main.go` | Tiny entry point that calls `cli.Main` |

Dependencies point inward: `teams` owns Microsoft endpoints and never imports cache, update or CLI code; `internal/app` defines the `Source` and `Store` ports it consumes; `internal/cache/sqlite` implements `Store`; `internal/update` defines its own `Source` and `Installer` ports with GitHub and filesystem adapters; `internal/cli` wires the real adapters and renders results. Tests replace the ports with fakes.

Team content operations are fixed GET calls; presence adds typed heartbeat and preferred-status calls. People lookup uses Microsoft Graph `/users`; `--from` filters messages on the canonical sender MRI. There is no generic request method and no send, edit, delete, react or mark-read operation.

## Releasing

```bash
git tag -a v0.7.0 -m "v0.7.0"
git push origin v0.7.0
```

A tag runs tests and GoReleaser through [`.github/workflows/release.yml`](.github/workflows/release.yml), publishing archives, checksums, notes and the Homebrew cask. `tms --version` reports the tagged version.

## Development

```bash
go test ./...
go vet ./...
```

The public SDK is the `teams` package (`github.com/eduvhc/tms/teams`), use cases and ports live in `internal/app`, storage is an adapter in `internal/cache/sqlite`, self-update lives in `internal/update` behind `Source` and `Installer` ports, and the command app is `internal/cli` behind a small `Backend` interface with `cmd/tms/main.go` as the tiny entry point. API endpoint notes are in [`docs/upstream-api.md`](docs/upstream-api.md). This is an unofficial project, not affiliated with Microsoft; use it only with accounts you are authorized to use and in line with your organization's policies.
