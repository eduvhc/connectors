# kit

Shared Go helpers for agent-facing command-line tools and their MCP servers.

## Packages

- `cliapp`: JSON output, flag reordering, date parsing, one-line truncation and private state files.
- `clock`: the time zone from a request, `TZ` or fallbacks; `today`, `tomorrow`, `yesterday` or a date as a day; RFC 3339 times shown in a zone.
- `text`: cutting text to a length, HTML to plain text without quoted replies, and stripping quoted mail and signatures.
- `command`: runs a command by absolute path without a shell, with a clean environment, a timeout, an output limit and redacted errors; `Parallel` runs calls with a concurrency limit, keeps their order and stops at the first error.
- `mcpserver`: typed MCP servers over stdio or Streamable HTTP, built on the official Model Context Protocol Go SDK.

The packages contain no domain clients, sessions or command implementations. Each tool keeps those in its own repository and imports only the helpers it needs.

```sh
cd kit
go test ./...
go vet ./...
```

## MCP server

Register typed tools and run them over stdio:

```go
server := mcpserver.New(mcpserver.Options{Name: "example", Version: "1.0.0"})
mcpserver.AddTool(server, mcpserver.ToolSpec{
	Name:        "status",
	Description: "Check the local sign-in.",
	Source:      "example status",
}, func(ctx context.Context, _ struct{}) (status, error) {
	return loadStatus(ctx)
})
err := server.ServeStdio(ctx)
```

Every tool is annotated `openWorldHint`, and `readOnlyHint` unless its spec sets `Write`. A write tool is `destructiveHint` only when it also sets `Destructive`. Annotations are hints: a server that must stay read-only registers no write tools. Integer fields accept numbers and numeric strings and round to integers before validation. A handler error is returned as a tool error; use `mcpserver.Faultf` for an expected error whose message should reach the model, or `Options.ErrorText` to map domain errors safely.

`Options.MaxResultBytes` defaults to 16 KiB. A larger JSON result is refused with a tool error; trim the result in the handler with `mcpserver.Fit`, which drops items from one end until the result fits and reports `truncated`. `mcpserver.Limit` applies a default and a maximum to a count.

HTTP mode requires a bearer token from the environment or a file path in an environment variable, serves `/healthz` without authentication and serves MCP at `/mcp`:

```go
err := server.ServeHTTP(ctx, mcpserver.HTTPOptions{
	Addr:         "127.0.0.1:8765",
	TokenEnv:     "EXAMPLE_MCP_TOKEN",
	TokenFileEnv: "EXAMPLE_MCP_TOKEN_FILE",
})
```
