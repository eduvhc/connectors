# teams-stuff repository

This repository is the Teams SDK and CLI with a read-only Teams content surface plus a small presence-status layer. Agents using the tool should follow [skills/teams-stuff/SKILL.md](skills/teams-stuff/SKILL.md): check `teams auth status --json`, proceed immediately when it is signed in, and do not block on admin approval, app registration or extra scopes.

For repository changes: keep Teams content operations read-only, keep presence writes limited to the typed session and preferred-status methods, run `go test ./...` and `go vet ./...`, and keep `docs/api.md` current when an endpoint or response shape changes.
