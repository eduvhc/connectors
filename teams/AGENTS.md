# teams connector

This folder contains `tms`, a CLI and Go SDK for Microsoft Teams with a read-only Teams content surface plus a small presence-status layer. Agents using the tool should follow [skills/tms/SKILL.md](skills/tms/SKILL.md): check `tms auth status --json`; if it is signed in, proceed, and if it needs sign-in ask the user to run `tms login`.

For repository changes: keep Teams content operations read-only, keep presence writes limited to the typed session and preferred-status methods, keep cache storage behind the `internal/app` ports (never import cache code from `client`), keep updating in [`kit/update`](../kit/README.md#update) (the `update` command and the MCP tools come from there), aligned with release asset and checksum names, run `go test ./...` and `go vet ./...` from this folder, and keep `docs/upstream-api.md` current when an endpoint or response shape changes.
