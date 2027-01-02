# Link the gitvalet skills into another project

For an AI agent working in a project that uses `github.com/behaviorengineering/gitvalet`. Inside this repository there is nothing to do: Cursor and Codex read `.agents/skills`, and each computer makes its own links for Claude Code in `.claude/skills`, named `octo_<skill>`, and git doesn't track them.

MUST NOT copy a skill unless links do not work on this computer and the user approves the copy.

## 1. Find the module

```bash
MOD="$(go list -m -f '{{.Dir}}' github.com/behaviorengineering/gitvalet)"
test -d "$MOD/.agents/skills" || echo "no .agents/skills under $MOD"
```

When `go list` is unavailable, use a checkout of this repository inside the project. MUST NOT guess a path.

## 2. Link each skill

Run from the project's root. `.agents/skills` serves Cursor and Codex, and `.claude/skills` serves Claude Code. The loop leaves anything that is already there and is not a link.

```bash
for skill in "$MOD"/.agents/skills/*/; do
  name="$(basename "$skill")"
  for folder in .agents/skills .claude/skills; do
    mkdir -p "$folder"
    if [ -e "$folder/$name" ] && [ ! -L "$folder/$name" ]; then
      echo "kept: $folder/$name is not a link"
    else
      ln -sfn "${skill%/}" "$folder/$name"
    fi
  done
done
```

On Windows, use a junction or a developer-mode link.

## 3. Keep the links out of git

When the module comes from the Go module cache, the links hold a path from this computer. Add them to the project's `.gitignore`, and run step 2 again after each upgrade. When it is a checkout inside the project, make the links relative and commit them.

## 4. Check

```bash
test -f .agents/skills/gitvalet-operator/SKILL.md && test -f .claude/skills/gitvalet-operator/SKILL.md && echo ok
```
