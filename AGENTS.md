# connectors repository

Read [README.md](README.md) first, then the README and `AGENTS.md` of the connector you change.

- Keep the layout in the README: a new connector copies it, and a new helper goes in `kit` only when it knows no
  service and a second connector needs it.
- Work from the connector's folder: `go vet ./...` and `go test ./...`. Run `gofmt -l .` before committing.
- No `.go` file over 200 lines, tests included. One job per file: one file per MCP tool or command, and shared test fakes
  and fixtures in their own `_test.go` files. CI fails on a longer file.
- Package names are short lowercase nouns without stutter (`update.Updater`, not `update.UpdateUpdater`; no `mcp` prefix
  inside package `mcp`).
- Never import private code, company names or internal endpoints into this public repository.
- Changing `kit` and a connector together is fine in one pull request; tag `kit` before the connector's release.
- Leave the code better than you found it. Every change gets a review of the code it touches: bugs, security, naming,
  file size and whether the design still fits. Refactor what that review finds in the same pull request when it is
  small, or in a follow-up pull request when it is not, each with a test that fails first.
- Before merging, `go test -race ./...`, `staticcheck ./...` and `govulncheck ./...` pass in every module the change
  touches, and CI is green.
- A weekly review session reviews the week's changes the same way, fixes what it finds in pull requests and releases
  them; see [README.md](README.md#reviews).
