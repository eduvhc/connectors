# teams-stuff repository

This repository is the read-only Teams SDK and CLI. Agents using the tool should follow [skills/teams-stuff/SKILL.md](skills/teams-stuff/SKILL.md): check `teams auth status --json`, proceed immediately when it is signed in, and do not block on admin approval, app registration or extra scopes.

For repository changes: keep the SDK read-only, run `go test ./...` and `go vet ./...`, and keep `docs/api.md` current when an endpoint or response shape changes.
