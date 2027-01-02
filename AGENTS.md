# Agents

This module is a Go library and CLI. Humans read [README.md](README.md).

**Load these skills before you operate or extend this module:**

1. [.agents/skills/README.md](.agents/skills/README.md) (index)
2. [.agents/skills/gitvalet-operator/SKILL.md](.agents/skills/gitvalet-operator/SKILL.md)
3. [.agents/skills/gitvalet-developer/SKILL.md](.agents/skills/gitvalet-developer/SKILL.md) (when changing packages or tests)

## Where agents find the skills

Skills live in `.agents/skills/`. Cursor and Codex read that folder themselves, and Claude Code finds each skill through a link in `.claude/skills/` that each computer makes for itself. Git doesn't track those links. A project that uses this module links them once with [.agents/BOOTSTRAP.md](.agents/BOOTSTRAP.md).

Resolve the module root when this library is only a Go dependency:

`go list -m -f '{{.Dir}}' github.com/behaviorengineering/gitvalet`

MUST keep host links pointing at this module's `.agents/` tree.
MUST NOT copy skill bodies into the host unless links fail and the user approves.

## Quality gates

From module root: `go tool task --list`. Typical flow: `go tool task hooks-install` (once per clone), `go tool task tidy`, `go tool task format`, `go tool task lint`, `go tool task vet`, `go tool task test`, `go tool task build`, `go tool task smoke`.

Pre-commit runs `gofumpt` on staged `.go` files after `go tool task hooks-install`.

## SonarCloud

This repository is scanned by SonarCloud. The SonarCloud organization is `behaviorengineering`. The project key is `behaviorengineering_gitvalet`.

SonarCloud uses Autoscan (automatic analysis) on `main` and on pull requests. The quality gate requires new-code security rating A.

This repository has no `providers/switchyard` submodule, so the Switchyard `sonar.exclusions` entry does not apply.
