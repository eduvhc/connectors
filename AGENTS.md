# connectors repository

Read [README.md](README.md) first, then the README and `AGENTS.md` of the connector you change.

- Keep the layout in the README: a new connector copies it, and a new helper goes in `kit` only when it knows no
  service and a second connector needs it.
- Work from the connector's folder: `go vet ./...` and `go test ./...`. Run `gofmt -l .` before committing.
- Never import private code, company names or internal endpoints into this public repository.
- Changing `kit` and a connector together is fine in one pull request; tag `kit` before the connector's release.
