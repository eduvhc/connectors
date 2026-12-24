# connectors

Go connectors that let you and your agents use a service from the terminal and over MCP. Each connector is one folder,
named after the service, with the same parts inside.

| Connector | Service | Program | Parts |
| --- | --- | --- | --- |
| [`teams`](teams) | Microsoft Teams | `tms` | `client`, `cli`, `mcp` |
| [`google`](google) | Gmail, Calendar, Drive, Docs, Tasks | `gmcp` | `client`, `mcp` |
| [`kit`](kit) | Shared helpers, no service | none | `mcpserver`, `cliapp`, `command`, `clock`, `text`, `telemetry`, `update` |

## Layout

```
<connector>/
├── client/        Go library that talks to the service
├── cli/           terminal commands, when the connector has its own CLI
├── mcp/           MCP tools, one file per tool
├── internal/      code only this connector uses
├── cmd/<program>/ the program: `<program> ...` and `<program> mcp`
├── .goreleaser.yaml
└── go.mod         module github.com/eduvhc/connectors/<connector>
```

- A folder is named after the service, never after the technology.
- Every program serves its MCP tools with the `mcp` subcommand, so a gateway runs `tms mcp` or `gmcp mcp` the same way.
- Imports only point down: `cmd` uses `cli` and `mcp`, they use `client`, and everything may use `kit`. `kit` knows no
  service, and nothing here imports private code.
- Every program has an `update` subcommand and, behind `--allow-update`, MCP tools to update and roll back, both from
  [`kit/update`](kit/README.md#update). Releases are found by tag prefix (`teams/v`, `google/v`).
- Private connectors live in a private repository with the same layout and import
  `github.com/eduvhc/connectors/kit` like any other module.

## Work on it

`go.work` joins the modules, so a change to `kit` and a connector is built and tested together:

```sh
cd teams && go vet ./... && go test ./...
```

CI runs `gofmt`, `go vet` and `go test` in every module on each pull request.

## Release

Each module is released on its own with a tag `<connector>/v<version>`:

```sh
git tag -a teams/v0.9.0 -m "teams v0.9.0" && git push origin teams/v0.9.0
```

A connector built against a changed `kit` (for example `kit/v0.2.0`, which adds `update`) needs that `kit` tagged first (`kit/v0.2.0`) and required in its `go.mod`,
because releases build with `GOWORK=off`. A `kit` tag publishes only the Go module. A connector tag runs its tests,
builds archives and checksums with GoReleaser, and publishes them on a GitHub release under the same tag. Install with
`go install` or mise from those releases; there is no Homebrew tap.
GoReleaser's own monorepo support is a paid feature, so the workflow publishes the release itself.

## Updates

[Renovate](https://docs.renovatebot.com/), GitHub's hosted app, follows `renovate.json` and only opens pull requests.
It waits until a release is three days old and groups routine Go module and Action updates every Monday before 06:00;
a minor update of a 0.x release gets its own PR. Security fixes skip the wait. A new `kit` release is proposed to
`teams` and `google` at once, in a PR of its own. The `go` directive moves by hand.

## Reviews

Every Monday at 08:00 Lisbon time a scheduled OpenCode session reviews what changed in the last week, in parallel per
package, with the checks in [AGENTS.md](AGENTS.md). It fixes what it finds in pull requests, each with a test that fails
first, merges them once CI is green, releases the connectors that changed and reports to the operator. It never changes
the homelab; Renovate proposes the new pins there.
