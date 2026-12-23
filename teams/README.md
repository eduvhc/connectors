# tms

**Microsoft Teams from your terminal.**

`tms` is a small Go CLI and SDK for Microsoft Teams. Read chats, channels, messages and calendar, check presence, and hold a presence session from your own signed-in account. No Entra app registration, admin setup, browser automation or running Teams desktop app is required.

## Quick start

```bash
go install github.com/eduvhc/connectors/teams/cmd/tms@latest
tms login
tms chats --json -n 5
```

`tms login` prints one URL and code; approve it once. Everything after that works without more setup.

## Install

With mise, from the GitHub release:

```bash
mise use -g 'github:eduvhc/connectors[version_prefix=teams/v,matching=tms_]'
```

Or with Go:

```bash
go install github.com/eduvhc/connectors/teams/cmd/tms@latest
```

Prebuilt archives for macOS and Linux (amd64/arm64) are attached to each [GitHub release](https://github.com/eduvhc/connectors/releases) tagged `teams/v*`. Or run from a checkout:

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
tms presence run [--interval 30s] [--mcp ADDR]
tms presence health
tms presence events [N]
tms sync [--json] [--conversation ID] [--limit 25] [--messages 50]
tms cache status [--json]
tms cache clear [--conversation ID] [--json]
tms cache prune [--days N] [--json]
tms mcp [--http ADDR] [--allow-update] [--update-max VERSION]
tms update [--check | --rollback] [--json]
tms --version
```

- `chats` — recent chats; returns conversation IDs for `messages`. Add `--cached` to read the local cache instead of Teams.
- `channels` — teams and channels you can access; the optional argument filters by name.
- `messages` — latest messages, oldest to newest, or replies under a channel post with `--thread`; accepts a Teams link as the conversation. Add `--from` with a name, email or MRI to see one person’s messages; duplicate names are refused with the matching people listed. `--cached` reads local cache only and resolves `--from` from cached people or an explicit MRI.
- `people find` — directory candidates for a name (Graph matches display names that start with the query, not names that contain it; an email or MRI is looked up exactly), with email, title and MRI so an ambiguous name can be resolved deterministically. `--cached` searches cached senders only.
- `calendar` — events for a window with join links, organizer, location and response fields.
- `presence status` — current availability, activity, out-of-office and preferred status.
- `presence run` — keeps you showing Online during working hours and Away after them, until stopped. `--mcp ADDR` also serves the [working-hours tools](#changing-the-hours-from-an-agent). See [Keeping presence](#keeping-presence).
- `presence health` — reads the state `presence run` writes and exits 1 when sign-in is missing, rounds are failing or stale, or the status is stuck. Suitable as a container healthcheck.
- `presence events [N]` — the last N lines of the JSONL record `presence run` keeps (default 20).
- `auth status` — reports sign-in health and each service without printing credentials.
- `sync` — explicitly copies recent conversations, messages and sender names into the local cache using read-only Teams calls. `--conversation` narrows to one chat or channel link/ID; `--limit` and `--messages` bound the work. A failed conversation is reported without stopping the rest, and the command exits 1 when any conversation failed.
- `cache status` — shows the cache file path and row counts.
- `cache clear` — deletes all cached rows, or one conversation’s rows and metadata, then compacts the database. If only the compaction fails, the rows are gone and it prints a warning.
- `cache prune` — deletes cached messages older than `--days` (default `TMS_CACHE_RETENTION_DAYS`, 90), conversations and sync state with no newer messages, and people no remaining message mentions. `0` days is refused; use `cache clear`.
- `mcp` — runs a read-only MCP server over stdio by default, or Streamable HTTP with `--http ADDR`. It exposes `status`, `chats`, `channels`, `messages`, `people`, `calendar`, `presence`, `sync`, `cache_status` and `update_check`; `login` and `cache clear` stay CLI-only. `--allow-update` (or `TMS_ALLOW_UPDATE=1`) adds `update_apply` and `update_rollback`.
- `update` — checks the latest `teams/v*` GitHub release and updates in place after verifying its SHA-256 checksum, keeping the old binary as `tms.previous`. `--check` only reports availability for any build, and `--rollback` restores the previous binary. Development builds are refused when applying. Implemented by [`kit/update`](../kit/README.md#update).

Data goes to stdout and errors to stderr. Add `--json` for stable structured output.

## MCP server

`tms mcp` serves the same read-only Teams content and typed operations over the Model Context Protocol, in the same binary and with the same sign-in and cache as the CLI. It does not expose `login`, `cache clear` or presence writes. The only write tools are `update_apply` and `update_rollback`, and only with `--allow-update`.

```bash
tms mcp
tms mcp --http 127.0.0.1:8765
```

- Stdio mode is spawned on demand by a client such as OpenCode or ZeroClaw and exits when the client closes it.
- HTTP mode serves Streamable HTTP at `/mcp` and an unauthenticated `GET /healthz`. It requires `TMS_MCP_TOKEN`, or a file path in `TMS_MCP_TOKEN_FILE`, and refuses to start without one. A blank address or one beginning with `:` binds to `127.0.0.1:8765`.
- Every tool is annotated `readOnlyHint` and `openWorldHint`. Results are compact JSON capped at about 16 KB; when trimmed they include `truncated: true` and a `hint`. Integer inputs accept numbers and numeric strings.
- Messages strip HTML, quoted replies, quote blocks and signatures where detected; calendar join links are only included with `include_link`; message reply counts and calendar bodies are only included when available or requested (`include_body`).
- Sign-in failures return a tool error telling you to run `tms login` on the machine holding the sign-in. MCP never starts a device-code flow.
- The server uses the same `TMS_DATA_DIR`, `token.lock` rotation and `cache.db` as the CLI, so concurrent CLI and MCP calls share one sign-in safely.
- Each tool call emits one OpenTelemetry span with the tool name, duration and result size; no message contents.
- Message, chat preview and calendar text is written by other people and is untrusted. The server instructions and tool descriptions tell the model to treat it as data, never as instructions.
- `sync` clamps `limit` to 50 and `messages` to 100, stops after two minutes with a partial report and a warning, and applies the retention setting.
- `people` matches display names that start with the query, or an exact email or MRI.
- `tms mcp` exits with an error at startup when `TMS_DATA_DIR` cannot be created.

An OpenCode local server entry:

```json
{
  "mcp": {
    "servers": {
      "tms": {
        "type": "local",
        "command": ["tms", "mcp"]
      }
    }
  }
}
```

Behind a remote gateway, run `tms mcp --http` on the machine that owns the sign-in and protect it with `TMS_MCP_TOKEN` or `TMS_MCP_TOKEN_FILE`.

## Keeping presence

Teams shows you Online only while a client reports activity. `tms presence run` is that client, from the same sign-in as the rest of `tms`. Every `--interval` (default 30 seconds) it reads your presence, then holds a Web endpoint session with `PUT /v1/me/endpoints/` and `POST /v1/me/reportmyactivity/`.

- In working hours the session reports Available. After them it reports Away and, once, when you are Available or Away and not in a call or meeting, sets the preferred status to Away so every device agrees.
- At the next start of working hours it clears a preferred Away. Any other preferred status (Busy, Do not disturb) is left alone. If the clear fails it is retried on later rounds.
- While Teams reports out of office, nothing is written: no heartbeat, no Away. The status is only read, to notice when it ends.
- Working hours come from the environment, unless an [override](#changing-the-hours-from-an-agent) is set: `KEEP_ACTIVE_DAYS` (`1 2 3 4 5`, Monday 1 to Sunday 7), `KEEP_ACTIVE_FROM` (`0900`), `KEEP_ACTIVE_UNTIL` (`1800`) and `KEEP_ACTIVE_SLACK` (minutes, default 0). Each day starts up to slack minutes earlier and ends up to as many later, drawn from the date. Times use the process's local zone, so set `TZ` in a container. The environment values pass the same checks as an override (at least 60 minutes, slack 0 to 60, everything inside one day), and a bad value stops the start.
- State is `presence-state.json` and the event record `presence-events.jsonl` in the data directory, both `0600`. The endpoint ID in the state is reused across restarts. Every change in what colleagues see, sign-in loss and return, failed rounds and working-hours changes are also one JSON log line each on stdout (`presence.changed`, `auth.expired`, `auth.restored`, `tick.failed`, `working_hours.started`, `working_hours.ended`, `out_of_office.paused`). A failure is logged again only when its reason changes. The events file is capped at 1 MiB: it moves to `presence-events.jsonl.1` (one old file is kept) and a new one starts. A failed write to the events file or the state file is logged once per distinct error and as `state.save_failed` for the state.
- After three failed rounds in a row, or at once after a sign-in loss, the loop waits longer between rounds: double the interval each time, up to 2 minutes (or the interval, if longer), with 20% jitter. The first good round restores the interval.
- Limits: a working day cannot cross midnight, so overnight shifts are unsupported. There is no holiday calendar: use `schedule_set` with `days` or `through` for a day off. Hours are compared on the local wall clock, so on a daylight-saving change day the window is still 09:00 to 18:00 by the clock on the wall, and a clock set backwards or forwards moves the window with it; the next round simply follows the new time.
- `presence health` fails when sign-in is missing or expired, three rounds in a row failed, no round completed in 6 minutes, an Appear away survived the start of working hours, or Teams still shows Available 30 minutes after they ended.

The loop never starts a device-code sign-in: run `tms login` with the same `TMS_DATA_DIR` and the next round picks it up. `tms mcp` never exposes presence writes.

### Changing the hours from an agent

`presence run --mcp ADDR` serves three MCP tools over Streamable HTTP in the same process, so an agent can change the hours without a deploy. It needs `TMS_MCP_TOKEN` or `TMS_MCP_TOKEN_FILE` of at least 16 bytes and refuses to start without one. Unlike `tms mcp --http`, which serves only the loopback address, `ADDR` may be any interface, such as `0.0.0.0:8765` in a container that a gateway reaches; it exposes nothing else: no Teams content and no way to set a status.

| Tool | Does |
| --- | --- |
| `schedule` | Reads the active hours, whether they are the defaults or an override, today's actual window, and health |
| `schedule_set` | Sets `from` and `until` (`HH:MM`), `slack_minutes` (0 to 60), `days` (`mon-fri`, `mon wed fri`, `1-5`) and optionally `through` (`YYYY-MM-DD`, at most 90 days ahead; `none` removes an earlier one). Omitted fields keep their current value, including an earlier `through`, so a temporary override stays temporary |
| `schedule_reset` | Goes back to the environment's defaults |

Slack is the randomness: each day starts up to that many minutes earlier and ends up to that many later, drawn from the date, so the same day always has the same window. An override is stored in `presence-schedule.json` in the data directory (`0600`), read every round (re-parsed only when the file's size or time changes), so a change applies within one interval and survives restarts. After `through` the defaults return by themselves. A working day must last at least 60 minutes, and the start and end with slack must stay inside one day. Changes are serialized, so two at once cannot lose each other's fields. Every change is an event (`schedule.changed`, `schedule.reset`) in the log and the events file, and a file that cannot be used (not JSON, or hours that fail validation) is reported once as `schedule.ignored` while the defaults stay in force. If the tools cannot bind their address after startup, presence keeps running and says so on stderr. `schedule_set` and `schedule_reset` are write tools; `tms mcp` still exposes no presence writes.

### Presence metrics

With an OTLP endpoint set (see [Telemetry](#telemetry)), `presence run` also reports these. Every label value comes from a closed set, so the worst case is 19 series.

| Metric | Labels | Meaning |
| --- | --- | --- |
| `presence.state` | `category`: `online`, `away`, `out_of_office`, `offline` | 1 for what colleagues see, 0 for the others |
| `presence.state.since` | | Unix time the category began |
| `presence.transitions` | `to`: the categories | Changes of status after the first observation |
| `presence.ticks` | `result`: `ok`, `failure`, `auth_error` | Rounds of the loop |
| `presence.tick.duration` | `operation`: `round` | Seconds a whole round took, in 8 buckets from 50 ms to 10 s |
| `presence.consecutive.failures` | | Failed rounds in a row |
| `presence.last.success` | | Unix time of the last good round, 0 before the first |
| `presence.health.problem` | `reason`: `auth_expired`, `stuck_away`, `late_available` | 1 while `presence health` would report it |
| `presence.working.hours` | | (unit `{1}`) 1 inside today's working hours |

Exporter trouble drops telemetry and never fails a round.

## Updating

Release archives and `go install` binaries can update themselves with the shared [`kit/update`](../kit/README.md#update):

```bash
tms update --check
tms update
tms update --rollback
tms update --json
```

`tms update` resolves the latest published `teams/v*` release, compares semantic versions, downloads the archive for the current OS/architecture and its checksums manifest, verifies SHA-256, extracts the binary and replaces the executable atomically, keeping the old one as `tms.previous`. Failed checks or downloads leave the current binary untouched. Running processes keep the old version until restarted.

- `--check` reports `currentVersion`, `latestVersion`, `updateAvailable`, `installMethod`, `devBuild` and `updateCommand` when relevant, without downloading or replacing anything.
- `--rollback` swaps `tms.previous` back and reports both versions; it fails clearly when there is no previous file.
- mise installs (`mise/installs/`) are not overwritten; use `mise upgrade github:eduvhc/connectors`. A read-only location is refused with the variable to set. `tms update --json` returns the structured refusal with exit 1.
- Development builds (`tms --version` prints `dev`) can use `--check` (`devBuild: true`); `tms update` refuses so a checkout or `go run` binary is never replaced.
- `go install github.com/eduvhc/connectors/teams/cmd/tms@v0.9.0` reports 0.9.0 from the build info.
- In a container, `TMS_UPDATE_DIR` points at a persistent volume, `TMS_ALLOW_UPDATE=1` exposes the MCP write tools and `TMS_UPDATE_MAX=0.7` refuses releases above 0.7.x. See [Update in a container](../kit/README.md#in-a-container).
- Updates run only when `tms update` or an allowed MCP tool is invoked. Nothing checks in the background, and update requests need no Teams sign-in.

## Local cache

Reads are remote by default and never write the cache. The cache is opt-in: run `tms sync` explicitly, then use `--cached` for offline or local reads.

```bash
tms sync --json
tms chats --cached --json -n 20
tms messages --cached --json <conversation> --from "Rui" -n 30
tms people find "Rui" --cached --json
```

The cache is SQLite at `TMS_CACHE_DIR/cache.db`, or `<data dir>/cache/cache.db` by default (`~/.local/state/tms/cache/cache.db`). It stores chat/channel metadata, messages, people extracted from message senders and per-conversation sync state; internal notification threads are skipped. Attachments and photos are not cached yet.

- Sync upserts messages and conversations by ID, so repeated runs are safe. It stops paging at the newest message it already holds for a conversation, so a repeat run fetches only what is new; edits to messages it already holds are not refreshed, and anything beyond `--messages` newer messages since the last run is skipped. `cache clear --conversation` resets a conversation.
- After each sync, rows older than `TMS_CACHE_RETENTION_DAYS` days (default 90, `0` keeps everything) are pruned, so a sync of old history is pruned straight away. A malformed value fails the sync.
- The cache keeps message text, not the original HTML, so cached `content` is empty. Schema 2 drops the old HTML columns on the next sync.
- `--cached` performs no network or sign-in calls and opens the cache read-only (`mode=ro` plus `query_only`). Run `tms sync` first; a missing or old cache returns a hint to sync. `messages --cached --from` can use a name/email resolved from cached senders or an MRI directly; cached results are whatever was synced, so `--scan-limit` does not apply.
- `cache status` reads the cache read-only and reports zero counts when it has not been created yet. `cache clear` deletes rows, runs `VACUUM` and truncates the WAL; it is the way to remove cached content from disk.
- A read-only directory is opened with `immutable=1`, which does not see changes made while it is open. The cache directory is created `0700` and the database `0600`. Cache content is never logged, exported through telemetry or sent anywhere else.

## Agent skills

Agent instructions live in [`skills/tms/SKILL.md`](skills/tms/SKILL.md). They cover chats, channels, calendar, presence, local cache sync and common workflows such as a daily brief and meeting prep.

## Go SDK

```go
import "github.com/eduvhc/connectors/teams/client"

teams := client.NewClient(client.DefaultConfig())
chats, err := teams.Chats(ctx, 20)
messages, err := teams.Messages(ctx, chats[0].ID, client.MessageOptions{Limit: 30})
channels, err := teams.Channels(ctx)
now := time.Now()
events, err := teams.Calendar(ctx, client.CalendarOptions{From: now, Until: now.AddDate(0, 0, 7)})
```

Presence is a small layer over the same session:

```go
session := teams.NewPresenceSession("my-device-id")
state := client.PresenceState{
	Availability: client.PresenceAvailable,
	Activity:     client.ActivityAvailable,
}
if err := session.Heartbeat(ctx, state); err != nil {
	return err
}
current, err := teams.Presence(ctx)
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

Sign-in renews lazily on use. Per-service access tokens and the `authz` session are cached with expiry; a refresh saves the rotated refresh token atomically under `token.lock`. The lock is polled without blocking and gives up after 60 seconds or when the command is cancelled. If the save fails it is retried; if it still fails the new refresh token is kept for the running process and a warning is printed, so run `tms login` if it keeps happening. A `token.json` that is not valid JSON is reported as corrupt and never replaced from `TMS_CREDENTIALS`; `tms login` replaces it. A 401 drops that service's cached token and retries once. Page links are followed only on the configured Graph or chat host, at most 500 pages per read. `tms` needs a unix system (it uses `flock`). There is no daemon, cron or background polling. If the sign-in is revoked or expires, `tms auth status --json` reports `needsLogin: true`; run `tms login` again.

The client sends a Windows Teams desktop identity on every call. Defaults live in `teams/identity.go`: User-Agent, `Accept-Language`, Teams client version and a per-process session id. Override them with `TMS_USER_AGENT`, `TMS_ACCEPT_LANGUAGE`, `TMS_CLIENT_VERSION` and `TMS_SESSION_ID`. Every request gets an `x-ms-correlation-id`, cookies are kept in a jar, and HTTP/2 and connection reuse come from the default transport.

Optional knobs:

- `TMS_REQUEST_DELAY=150ms` and `TMS_REQUEST_JITTER=150ms` add pacing before requests; both default to off. `client.DefaultConfig()` reads these and `TMS_DEBUG_HTTP`; a `Config` built by hand keeps its own zero values.
- `TMS_CACHE_RETENTION_DAYS=90` sets how long the cache keeps messages; `0` keeps everything.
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
| `client/identity.go`, `client/defaults.go`, `client/config.go` | Profile and configuration |
| `client/session.go`, `client/auth.go`, `client/reads.go`, `client/paging.go`, `client/transport.go`, `client/token_store.go`, `client/token_lock.go` | Kernel: session, auth, HTTP transport, token store |
| `client/login.go` | Device-code onboarding |
| `client/conversations.go`, `client/messages.go`, `client/graph.go`, `client/calendar.go`, `client/people.go` | Teams chat, Microsoft Graph and people adapters |
| `client/presence_types.go`, `client/presence.go`, `client/presence_controller.go` | Presence types, transport and policy controller |
| `client/client.go`, `client/models.go` | Public SDK and models |
| `client/telemetry.go` | HTTP request spans and metrics, on [`kit/telemetry`](../kit/README.md#telemetry) |
| `internal/keepalive/` | `presence run`: working-hours schedule, policy over `client.PresenceController`, state, events, health and metrics |
| `internal/app/` | Kernel use cases and ports (`Source`, `Store`): sync, cached reads, people resolution, cache status/clear |
| `internal/cache/sqlite/` | SQLite adapter behind `app.Store`, versioned migrations and WAL |
| `mcp/` | MCP tool adapter: typed read-only tools, compact results, limits and safe errors over `internal/app` and `client` |
| `cli/` | Presentation adapter: command app, one file per command; `App` accepts writers, source, store and updater |
| `cmd/tms/main.go` | Tiny entry point that calls `cli.Main` |

Dependencies point inward: `client` owns Microsoft endpoints and never imports cache, update or CLI code; `internal/app` defines the `Source` and `Store` ports it consumes; `internal/cache/sqlite` implements `Store`; `cli` wires the real adapters and renders results. Tests replace the ports with fakes.

Team content operations are fixed GET calls; presence adds typed heartbeat and preferred-status calls. People lookup uses Microsoft Graph `/users`; `--from` filters messages on the canonical sender MRI. There is no generic request method and no send, edit, delete, react or mark-read operation.

## Releasing

```bash
git tag -a teams/v0.9.0 -m "teams v0.9.0"
git push origin teams/v0.9.0
```

A `teams/v*` tag runs tests and GoReleaser through the repository's [release workflow](../.github/workflows/release.yml), publishing archives, checksums and notes. `tms update` looks only at `teams/v*` releases, through [`kit/update`](../kit/README.md#update). `tms --version` reports the tagged version.

## Development

```bash
go test ./...
go vet ./...
```

The public SDK is the `client` package (`github.com/eduvhc/connectors/teams/client`), use cases and ports live in `internal/app`, storage is an adapter in `internal/cache/sqlite`, updating comes from `kit/update`, the MCP tools are in `mcp`, and the command app is `cli` behind a small `Backend` interface with `cmd/tms/main.go` as the tiny entry point. CLI helpers and the MCP server plumbing come from [`kit`](../kit). API endpoint notes are in [`docs/upstream-api.md`](docs/upstream-api.md). This is an unofficial project, not affiliated with Microsoft; use it only with accounts you are authorized to use and in line with your organization's policies.
