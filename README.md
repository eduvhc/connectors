# teams-stuff

A small read-only Go SDK and CLI for Microsoft Teams using your own account. Read chats, channels, messages, threads and calendar from a terminal or from Go, with no Entra app registration, admin consent, browser automation or running Teams desktop app.

It signs in with Microsoft's device-code flow through the Teams desktop client ID, stores the refresh token locally with mode `0600`, and mints per-service tokens from it. Chats, messages and threads come from the Teams chat service; channels and calendar come from Microsoft Graph with the Teams client's existing grant. The endpoint map and permission findings are in [docs/api.md](docs/api.md).

## Install

```bash
go install github.com/eduvhc/teams-stuff/cmd/teams@latest
```

Or from a checkout:

```bash
go run ./cmd/teams login
```

## CLI

```bash
teams login
teams auth status
teams chats -n 20
teams channels [filter]
teams messages <conversation> -n 30 [--thread ROOT]
teams calendar [--from today] [--days 7] [--timezone Europe/Lisbon] [--limit 100]
```

Add `--json` to any read command for structured output. Conversation IDs come from `teams chats` and `teams channels`; `teams messages` also accepts a Teams deep link. `teams auth status` checks each service and reports the discovered region and chat service without printing tokens.

State lives in `~/.local/state/teams-stuff` on a workstation, or `/data` in a container; `TEAMS_DATA_DIR` overrides it. `TEAMS_TIMEZONE` sets the default calendar time zone. Do not copy a token between machines.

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

Only data the signed-in account can access is returned. The chat, `authz` and presence services are undocumented Teams client APIs and can change without notice; `teams auth status` and clear errors show when Microsoft changes paths. Conditional Access can still refuse device-code sign-in or a particular service.

## Development

```bash
go test ./...
```

No secrets or token files belong in this repository.
