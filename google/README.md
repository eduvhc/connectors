# google

The `google` connector: `gmcp`, a small MCP server for Gmail, Google Calendar, Drive, Docs and Tasks, built on the
[Google Workspace CLI](https://github.com/googleworkspace/cli) (`gws`) and
[kit](../kit). It exposes 12 task-shaped tools instead of one per API method, so an
agent's context stays small.

| | Google's MCP servers | gmcp |
| --- | --- | --- |
| Tools | 71 | 12 |
| `tools/list` | about 650,000 characters | about 11,000 characters |

## Tools

| Tool | Does |
| --- | --- |
| `mail_search` | Messages matching a Gmail query: sender, subject, date, snippet, unread |
| `mail_read` | A thread as plain text, without quoted replies or signatures |
| `mail_draft` | Creates or updates a draft; with `thread_id`, a reply with the right recipient, subject and headers |
| `mail_send` | Sends a draft |
| `mail_label` | Archive, read, unread, star, unstar, trash, untrash, or add and remove labels by name |
| `calendar_events` | Events in a range across the primary and selected calendars |
| `calendar_write` | Creates or changes an event, or answers an invitation |
| `drive_search` | Files by name or text, or a Drive `q` expression |
| `drive_read` | A file's text: Docs and Slides as text, Sheets as CSV |
| `doc_write` | Creates a Doc or appends text to one |
| `tasks_list` | Open tasks across all lists, by due date |
| `tasks_write` | Creates, changes, completes or reopens a task |

- Nothing deletes permanently: trash is the strongest action and can be undone. No sharing, permission or filter
  changes.
- `mail_send` is a separate tool so a gateway or client can block it, or ask before it runs.
- Results are compact JSON, trimmed to 14 KB with `truncated` set when something was left out. Times are shown in
  `TZ`, default Europe/Lisbon.

## Run

`gws` must be installed and signed in, or given an `authorized_user` credential.

```sh
gmcp mcp                       # stdio
gmcp mcp --http 127.0.0.1:8766 # Streamable HTTP, needs GMCP_TOKEN or GMCP_TOKEN_FILE
gmcp update --check            # newer google/v* release?
```

| Variable | Use |
| --- | --- |
| `GWS_PATH` or `--gws` | The `gws` binary; default the one on `PATH` |
| `GOOGLE_WORKSPACE_CREDENTIALS` | An `authorized_user` JSON, written to a private temporary file for `gws` |
| `GOOGLE_WORKSPACE_CLI_CREDENTIALS_FILE` | A credential file `gws` reads, when the JSON isn't given |
| `TZ` | The time zone for dates and times |
| `GMCP_ALLOW_UPDATE` | `1`, or `--allow-update`, adds the `update_apply` and `update_rollback` tools |
| `GMCP_UPDATE_DIR` | A writable directory, for containers: updates and the previous binary go there |
| `GMCP_UPDATE_MAX` | `MAJOR` or `MAJOR.MINOR`, or `--update-max`: never update above it |

`gws` runs with only these variables, `HOME` and the TLS certificate paths. Each tool call starts `gws` once, about
0.3 to 1.5 seconds; list tools fetch details five at a time.

## Update

`gmcp update` installs the latest `google/v*` release after checking its SHA-256 and keeps the old binary as `gmcp.previous`;
`gmcp update --check` only looks and `gmcp update --rollback` restores it. `gmcp mcp` always offers the read-only
`update_check` tool, and `update_apply` and `update_rollback` only with `--allow-update`; these three are extra to the 12 tools
above. The server stays the old version until the client reconnects. mise installs are updated with
`mise upgrade github:eduvhc/connectors`. Everything is in [`kit/update`](../kit/README.md#update), including how a container
uses a persistent volume.

## Layout

| Path | Purpose |
| --- | --- |
| `client/` | Runs `gws` with a clean environment and turns its errors into sign-in or API errors |
| `mcp/` | One file per tool; shared Gmail and Calendar types in `gmail.go` and `calendar.go` |
| `cmd/gmcp/` | The program: `gmcp mcp`, `gmcp update` and `gmcp version` |

## Develop

```sh
go vet ./...
go test ./...
```

Tests run every tool against a fake `gws` that records its arguments, and fail if `tools/list` grows past 12,000
characters or a tool deletes.
