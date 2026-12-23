# gws-mcp repository

An MCP server over the `gws` CLI. Read [README.md](README.md) first.

- One file per tool in `internal/tools`, named after the tool. Shared Gmail and Calendar types live in `gmail.go` and
  `calendar.go`; anything another MCP server could use belongs in `github.com/eduvhc/toolkit` instead.
- Never add a tool that deletes permanently, shares, or changes permissions or filters. Write tools set `Write`, and
  `Destructive` when they remove or trash something.
- Keep `tools/list` under the budget in `tools_test.go`: one-sentence descriptions, few inputs, short schema text.
- Run `go vet ./...` and `go test ./...` before committing.
