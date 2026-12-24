# kit

Shared Go helpers for agent-facing command-line tools and their MCP servers.

## Packages

- `cliapp`: JSON output, flag reordering, date parsing, one-line truncation and private state files.
- `clock`: the time zone from a request, `TZ` or fallbacks; `today`, `tomorrow`, `yesterday` or a date as a day; RFC 3339 times shown in a zone.
- `text`: cutting text to a length, HTML to plain text without quoted replies, and stripping quoted mail and signatures.
- `command`: runs a command by absolute path without a shell, with a clean environment, a timeout, an output limit and redacted errors; `Parallel` runs calls with a concurrency limit, keeps their order and stops at the first error.
- `mcpserver`: typed MCP servers over stdio or Streamable HTTP, built on the official Model Context Protocol Go SDK.
- `telemetry`: OpenTelemetry metrics and traces over OTLP/HTTP, switched on only by an `OTEL_EXPORTER_OTLP_*ENDPOINT` variable, and an enum gauge for a state from a closed set.
- `update`: a program updates itself from its GitHub release, with a kept previous binary, rollback, an optional writable install directory, and ready-made `update` subcommand and MCP tools.

`update` talks only to GitHub releases, when a command or tool asks it to; `telemetry` talks only to the OTLP endpoint the deployment configures, and to nothing when none is set. The packages contain no domain clients, sessions or command implementations. Each tool keeps those in its own repository and imports only the helpers it needs.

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

Every tool is annotated `openWorldHint`, and `readOnlyHint` unless its spec sets `Write`. A write tool is `destructiveHint` only when it also sets `Destructive`. Annotations are hints: a server that must stay read-only registers no write tools. Integer fields, including nested ones, accept numbers and numeric strings that hold a whole number in range, matched to field names like `encoding/json`; a fractional or out-of-range value fails validation instead of being rounded. A handler error is returned as a tool error; use `mcpserver.Faultf` for an expected error whose message should reach the model, or `Options.ErrorText` to map domain errors safely. Without `ErrorText`, any other error reaches the model only as `internal error; see server logs`, and the real error goes to `Options.Logger` (or `slog.Default`). Registering two tools with one name panics.

`Options.MaxResultBytes` defaults to 16 KiB. A larger JSON result is refused with a tool error. The SDK sends that JSON twice, as `structuredContent` and as escaped text, so `Options.MaxWireBytes` (off by default) bounds the whole encoded result, and `ToolCall.ResultBytes` is always the wire size; trim the result in the handler with `mcpserver.Fit`, which drops items from one end until the result fits and reports `truncated` (`FitBy` takes `DropFront` or `DropBack`). `mcpserver.Limit` applies a default and a maximum to a count.

HTTP mode requires a bearer token from the environment or a file path in an environment variable. `ServeHTTP` is `Prepare`, which reads the token and checks the address once, then `Serve`, which binds and serves until the context ends; call them separately to fail at startup on a bad token and still serve in the background. Both refuse a token under 16 bytes (`HTTPOptions.MinTokenLength`) and an address that is not loopback unless `AllowNonLoopback` is set; it warns about a token file readable by group or others, caps request bodies at 1 MiB (`MaxRequestBodyBytes`), sets read, idle and header limits, and rejects cross-origin browser requests to `/mcp`. `HTTPHandler` applies only the minimum length you set, serves `/healthz` without authentication and serves MCP at `/mcp`:

```go
err := server.ServeHTTP(ctx, mcpserver.HTTPOptions{
	Addr:         "127.0.0.1:8765",
	TokenEnv:     "EXAMPLE_MCP_TOKEN",
	TokenFileEnv: "EXAMPLE_MCP_TOKEN_FILE",
})
```

## Update

`update` finds the newest non-draft, non-prerelease release whose tag starts with `TagPrefix`, downloads the archive for
the running OS and architecture (`<binary>_<version>_<os>_<arch>.tar.gz`) and its `<binary>_<version>_checksums.txt`,
verifies SHA-256 and replaces the binary atomically. Only linux and darwin on amd64 and arm64 are supported.

```go
var program = update.Program{Repo: "eduvhc/connectors", TagPrefix: "teams/v", Binary: "tms"}

func main() {
	os.Exit(update.Run(program, version, func(version string) int {
		return runProgram(version)
	}))
}

// the `update` subcommand
code := program.Command(version)(ctx, args, os.Stdout, os.Stderr)

// the `mcp` subcommand: --allow-update and --update-max
updates := update.BindFlags(flags, program)
_ = flags.Parse(cliapp.ReorderFlags(args, updates.ValueFlags()))
cfg := updates.Config(version)
server := mcpserver.New(mcpserver.Options{Name: "tms", Version: version, Update: &cfg})
```

`Run` re-executes into the update directory's newer binary (`Prefer`) and then resolves the version. `mcpserver.Options.Update`
registers the tools, so a connector writes none of that itself.

- `Check`, `Apply` and `Rollback` return a `Result`: `currentVersion`, `latestVersion`, `restoredVersion`, `updateAvailable`,
  `updated`, `rolledBack`, `restartRequired`, `installMethod`, `updateCommand`, `devBuild`, `max`.
- `Source` and `Installer` are interfaces; `update.New(cfg, update.WithSource(s), update.WithInstaller(i))` swaps them, so
  tests need no network or files.
- Version: an empty or `dev` `Config.Version` is read from the build info, so `go install ...@v0.9.0` reports 0.9.0. A
  `(devel)` build stays `dev`, can `Check`, and refuses `Apply` and `Rollback`.
- Apply keeps the replaced binary as `<binary>.previous` with the same mode. `Rollback` swaps the two atomically, so a
  second rollback goes forward again, and fails with `ErrNoPrevious` when there is no previous file.
- Apply is idempotent until restart: when the state file already names the latest version it does nothing, so `.previous`
  keeps the binary before the first update. A byte-identical binary never overwrites `.previous`. `Apply` and `Rollback`
  hold an `flock` on `<binary>.update.lock` (unix), waiting for another process up to two minutes.
- Before replacing anything, `Apply` runs the staged binary with `Config.SmokeArgs` (default `--version`, ten seconds;
  an empty non-nil slice turns it off) and refuses a binary that fails. Manual recovery if a bad binary got through:
  `mv <binary>.previous <binary>`.
- A mise install (`/mise/installs/`), Homebrew (`/Cellar/`, `/Caskroom/`) or Nix (`/nix/store/`) install is refused with its
  command: `mise upgrade github:<repo>`, `brew upgrade <binary>`, `nix profile upgrade <binary>`. A location that is not
  writable is refused at run time with the environment variable to set, not by policy: the same binary works where it can
  write.
- `<binary>.update.json` next to the written binary records `current`, `previous`, their `sha256` and release URLs, and
  `updatedAt`, so an operator or agent can see what ran and what a rollback restores. A state whose `sha256` does not match
  the binary is ignored by `Apply`, `Rollback` and `Prefer`.
- Pseudo-versions (`0.0.0-…`, `…-yyyymmddhhmmss-hash`) and `+dirty` builds count as development builds. `Repo`
  (`owner/name`), `TagPrefix` and `Binary` are required. Assets are named from the tag's exact version, so `teams/v1.2`
  looks for `tms_1.2_…`.
- Releases are read page by page (at most 10 pages of 100) until one matches. `GITHUB_TOKEN` or `GH_TOKEN` is sent to
  the API, never to asset downloads, to lift rate limits.
- Downloads and redirects must be https. Connections, headers and idle body reads have deadlines instead of one flat
  timeout, so a 128 MiB archive over a slow link works while a stalled one fails after 30 seconds.
- The checksum guards against corruption, not against a compromised release: the checksums file comes from the same
  release as the archive, and there are no signatures. Trust in the release is trust in the repository.

### Command

`update.Command(updater)` is the whole `update` subcommand: `update` installs, `update --check` only looks,
`update --rollback` restores, and `--json` prints the `Result`. A managed install with `--json` prints the result and exits 1.

### MCP tools

`mcpserver.Options.Update` registers `update_check` always, and `update_apply` and `update_rollback` only when
`Config.AllowWrite` is true, which `--allow-update` or `<PROGRAM>_ALLOW_UPDATE=1` set. The names are fixed so a gateway can allow or deny them by name. Each write tool's description tells the
agent that the running server keeps the old version until the client restarts or reconnects, to make one test call, and to call
`update_rollback` and reconnect if it fails.

### In a container

An image's filesystem is often read-only, and a restart discards writes to it. Mount a persistent volume and point the program at it:

| Variable | Use |
| --- | --- |
| `<PROGRAM>_UPDATE_DIR` | Writable directory, for example `/data/bin`. `Apply` and `Rollback` work there and leave the image's binary alone |
| `<PROGRAM>_ALLOW_UPDATE` | `1` exposes `update_apply` and `update_rollback` over MCP |
| `<PROGRAM>_UPDATE_MAX` | `MAJOR` or `MAJOR.MINOR`: never offer a release above it, so `0.7` allows only 0.7.x |

```sh
docker run -v tms-bin:/data/bin -e TMS_UPDATE_DIR=/data/bin -e TMS_ALLOW_UPDATE=1 -e TMS_UPDATE_MAX=0.7 image tms mcp
```

The first `Apply` writes the new binary and `tms.previous` (a copy of the image's binary) to the volume. `update.Prefer(cfg)`,
called first in `main`, runs `exec` on `<dir>/<binary>` when the version in its state file is newer than the running
version, within `<PROGRAM>_UPDATE_MAX`, and the directory and file belong to the current user, are not group or world
writable, and the file matches the recorded `sha256`; `<PROGRAM>_UPDATE_REEXEC` guards against loops and `Run` removes it
from the re-executed program's environment. `Run` prints a note to stderr when the exec fails and carries on with the
installed binary. After a rollback the state file names the restored version, and `Prefer` runs it only while it is
still newer than the image's binary. Deleting the volume returns to the image. The program is still the old
version until the process restarts, which in a container means the gateway reconnects or the container restarts.

## Telemetry

`telemetry.Start` reads the standard `OTEL_*` variables and returns `nil` when no endpoint is set or `OTEL_SDK_DISABLED` is true. A `nil` `*Telemetry` is safe: `Meter` and `Tracer` return no-op ones and `Shutdown` does nothing, so callers never branch on whether telemetry is on. `Options.Name` and `Version` are defaults; `OTEL_SERVICE_NAME` and `OTEL_RESOURCE_ATTRIBUTES` override them, so a deployment names the service. `OTEL_METRIC_EXPORT_INTERVAL` and `OTEL_EXPORTER_OTLP_*` control the rest. `Start` also sets the global OpenTelemetry providers for code that uses them.

```go
started, _ := telemetry.Start(ctx, telemetry.Options{Name: "example", Version: version})
defer started.Shutdown(context.Background())

meter := started.Meter("example")
ticks, _ := meter.Int64Counter("example.ticks")
ticks.Add(ctx, 1, metric.WithAttributes(attribute.String("result", "ok")))
```

Declare instruments with the OpenTelemetry API; the package adds only what every tool would otherwise repeat. `Enum` registers an observable gauge for a state with a fixed set of values: it reports 1 for the current value and 0 for the others on every collection, so the series count is the number of values and an unexpected value adds none.

```go
telemetry.Enum(meter, "example.state", "category", []string{"online", "away", "offline"}, func() string { return current() })
```

Keep label values to closed sets, never free text or identifiers, so the series count stays bounded.
