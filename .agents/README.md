# gitvalet skills for AI agents

Operator and developer agent pack for the gitvalet module (forge API + git plumbing).

Canonical source lives here. Inside this repository, agents find the skills without any setup. A project that uses it links them by following [BOOTSTRAP.md](BOOTSTRAP.md).

**Minimal prompt:**

> Link the gitvalet skills using BOOTSTRAP.md

## Package map

| Package | Role |
|---------|------|
| `forgeclient` | Cross-forge API (`git-pkgs/forge`) |
| `gitclone` | Pinned checkout (`git-pkgs/clone`) |
| `gitexec` | Injectable CLI with deadlines, retries, `MaxConcurrent` cap and OpenTelemetry spans |
| `gitrun` | Authenticated git subprocess helper |
| `gitinspect` | Read-only repo inspection |
| `gitfetch` | Fetch TTL cache |
| `gitmutate` | Explicit mutating git operations |
| `auth` | Token to `http.extraHeader` mapping |

## CLI

Always invoke an explicit subcommand. Bare `gitvalet` prints the agent guide only.

Mutating `sync` requires `--yes` or `--dry-run`.
