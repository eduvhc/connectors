# teams-stuff

A small read-only Go SDK and CLI for Microsoft Teams using your own account. Read chats, channels, messages, threads and calendar from a terminal or from Go, with no Entra app registration, admin consent, browser automation or running Teams desktop app.

It signs in with Microsoft's device-code flow through the Teams desktop client ID, stores the refresh token locally with mode `0600`, and mints per-service tokens from it. Chats, messages and threads come from the Teams chat service; channels and calendar come from Microsoft Graph with the Teams client's existing grant. The endpoint map and permission findings are in [docs/api.md](docs/api.md).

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

`TEAMS_CREDENTIALS` holds the saved JSON, a bare refresh token, or a path to a file with either. When it is a path, it is read once and the result is seeded into an empty `TEAMS_DATA_DIR` as `token.json` with mode `0600`; later runs use and rotate that local file. An existing `token.json` always wins over the seed, so remove it to re-seed from a new secret. Keep one active machine per saved sign-in, or copy the rotated `token.json` before moving the sign-in to another machine.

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

The package is read-only by construction: data calls are fixed GET operations and there is no generic request or write method. That matters because the first-party Teams token carries broader pre-authorized scopes than a dedicated read-only app.

Only data the signed-in account can access is returned. The chat and `authz` services are undocumented Teams client APIs and can change without notice; `teams auth status` and clear errors show when Microsoft changes paths. Conditional Access can still refuse device-code sign-in or a particular service.

## Client identity

The client sends the same Windows Teams desktop identity on every call. The defaults live in `identity.go`: User-Agent, `Accept-Language` and the Teams client version. Override them with `TEAMS_USER_AGENT`, `TEAMS_ACCEPT_LANGUAGE` and `TEAMS_CLIENT_VERSION` when the desktop client moves.

## Development

```bash
go test ./...
```

No secrets or token files belong in this repository.
