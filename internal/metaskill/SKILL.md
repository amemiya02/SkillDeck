---
name: skill-manager
description: Manage the user's shared AI agent skill library via SkillDeck (skilldeck MCP server or sd CLI) — list, search, inspect, install, update, remove, link or unlink skills per agent or project workspace, scan and adopt or track scattered skills, merge duplicates, scaffold new skills, and run health checks. Use whenever the user asks what skills are installed or active, wants Claude Code, Cursor, Codex, Gemini CLI, OpenCode, Copilot, or a custom agent (globally or in one repo) to gain or lose a skill, wants to adopt or deduplicate existing skills, or troubleshoots a missing skill. Prefer SkillDeck over direct agent-folder edits so ~/.skilldeck/store/ and manifest.toml stay the single source of truth.
license: MIT
version: 1.1.0
tags:
  - skills
  - skilldeck
  - mcp
  - tooling
---

# Skill Manager (SkillDeck / `sd`)

Use SkillDeck as the single source of truth (`~/.skilldeck/store/` + `~/.skilldeck/manifest.toml`, overridden by `SKILLDECK_HOME` or `--home <dir>`) for all agent skill operations. Route every install, toggle, adoption, and repair through SkillDeck MCP tools or `sd` rather than manually creating symlinks, copying folders, or deleting directories inside agent skill paths.

## Before doing anything

1. **Prefer native `skilldeck` MCP tools** when the `skilldeck` MCP server is connected:
   - Read & audit: `list_skills`, `search_skills`, `inspect_skill`, `validate_skill`, `run_doctor`
   - Toggle projections: `enable_skill`, `disable_skill`
   - Acquire & create: `install_skill`, `adopt_skill` (`mode: "adopt"` or `"track"`), `scaffold_skill`
2. **Fall back to the `sd` CLI** when MCP tools are unavailable (or for CLI-only operations like `scan`, `merge`, `update`, `remove`, `agents`, and `workspace`). Resolve `sd` first:
   ```bash
   command -v sd
   ```
   If neither `skilldeck` MCP tools nor `sd` is available, stop and ask the user to install `sd` or connect the `skilldeck` MCP server instead of editing agent directories by hand.
3. **Always pass `--json` (and `--yes` when non-interactive) with `sd`.** Human tables are for display; `--json` emits deterministic stdout JSON and structured stderr error envelopes:
   ```json
   {"error": "...", "code": "conflict", "exit_code": 4, "conflict": {"path": "...", "existing_kind": "...", "reason": "..."}}
   ```
   Exit codes are stable across scripts:
   - `0`: success
   - `1`: runtime error
   - `2`: usage error (`usage`)
   - `3`: skill not found (`not_found`)
   - `4`: safety conflict (`conflict`)
   - `5`: `sd doctor` reported one or more errors (`unhealthy`)

### When an operation is refused

SkillDeck never overwrites or deletes an unmanaged directory, file, or foreign link. On exit code `4` (`code: "conflict"`), inspect the `conflict` object, report the exact `path` and `reason` to the user, confirm nothing was modified, and offer the safe recovery path:

| Refusal / Error | From | What to tell the user & safe recovery |
|---|---|---|
| Unmanaged dir, file, or foreign link at target path (exit `4`) | `sd link` / `enable_skill` | Target path already holds unmanaged content and was left untouched. Offer `sd adopt <path>`, `sd merge <path>` (if it duplicates a managed skill), or ask them to move it aside first. Never delete it for them. |
| Refusing to adopt a symlink/junction directly (`existing_kind: "link"`, exit `4`) | `sd adopt` / `adopt_skill` | SkillDeck refuses to move a symlink into the store. Adopt the real target directory, or index it in place with `sd track <path>`. |
| Skill ID already exists in manifest (exit `4`) | `sd adopt` / `sd track` | If it is a duplicate copy of the managed skill, run `sd merge <path>`; if it is a distinct skill, pass `--id <new-id>` or `--allow-rename`. |
| Copy differs from library version (exit `4`) | `sd merge` | Contents differ from `~/.skilldeck/store/<id>`. Ask whether to keep the library version (`sd merge <path> --force`, which backs up the replaced copy to `~/.skilldeck/backups/`) or keep both (`sd adopt <path> --allow-rename`). |
| Skill already exists in canonical store | `sd add` / `install_skill` | Overwriting replaces `~/.skilldeck/store/<id>` wholesale. Ask before passing `--overwrite` (`overwrite: true`). |
| `source_type` is not `git` | `sd update` | Only `git`-sourced skills can pull remote updates (`local-adopted`, `local-tracked`, and `scaffolded` skills have no git upstream). |

Never pass `--force` (`sd merge`) or `--overwrite` (`sd add` / `install_skill`) on your own.

## Mental model

Keep three states separate:

- **Canonical store (`~/.skilldeck/store/<id>/`)**: single managed copy for `git`, `local-adopted`, and `scaffolded` skills.
- **Tracked in place (`local-tracked`)**: indexed at its original path without moving files (ideal for Git-committed project skills). `sd remove` unregisters it and removes projections while preserving its source directory on disk.
- **Projections**: links (`symlink` on Unix, NTFS `junction` on Windows, or hash-tracked `copy`) placed in global agent dirs or project workspaces. Adding a skill to the store does **not** expose it to any agent until projected with `--target` / `targets` or `sd link` / `enable_skill`.

Built-in agent IDs (use hyphens; run `sd agents --json` to check detected status and custom agents):
- `claude-code` (`~/.claude/skills`, project `.claude/skills`)
- `cursor` (`~/.cursor/skills`, project `.cursor/skills`)
- `codex` (`~/.codex/skills`, project `.codex/skills`)
- `gemini-cli` (`~/.gemini/skills`, project `.gemini/skills`)
- `opencode` (`~/.config/opencode/skills`, project `.opencode/skills`)
- `copilot` (`~/.agents/skills`, project `.github/skills` / `.agents/skills`)

## Operations reference

### List, search, inspect & agents

```bash
sd list --json
sd list --agent claude-code --json
sd list --workspace /abs/path/to/repo --json
sd list --source git --json
sd search "<query>" --json
sd inspect <id> --json
sd inspect <id> --file references/guide.md --json
sd agents --json
```

In MCP, `inspect_skill` defaults to `include_body: false` to keep context compact; pass `include_body: true` or `file_path` only when needed.

### Install (`add` / `install_skill`)

```bash
# GitHub repo, subdirectory tree URL, blob SKILL.md URL, or owner/repo shorthand
sd add https://github.com/owner/repo/tree/main/skills/my-skill -t claude-code --yes --json
sd add owner/repo/skills/my-skill -t claude-code -t codex --yes --json

# Multi-skill repo: pick specific skill IDs
sd add https://github.com/owner/repo --skill skill-a --skill skill-b -t claude-code --yes --json

# Arbitrary git URL (SSH / non-GitHub HTTPS) or local directory
sd add git@github.com:owner/private-skills.git --yes --json
sd add ./my-local-skill -t cursor --yes --json
```

Source resolution order:
1. Starts with `./`, `../`, `/`, `~/`, or exists as a local path → local folder
2. Starts with `git@` or `ssh://` → host `git` CLI
3. `github.com/owner/repo` (including `/tree/<ref>/<subpath>` and `/blob/<ref>/<subpath>/SKILL.md`) or `owner/repo[/subpath]` → GitHub tarball over HTTPS (falls back to `git` for private repos)
4. Any other `http://` or `https://` URL → host `git` CLI

Default installs into the store only unless `-t` / `--target` (`targets` in MCP) is passed. Always verify after install with `inspect_skill` / `sd inspect <id> --json` and report the linked targets and validation state back to the user.

### Link & unlink (global agents and workspaces)

```bash
# Global agent projection
sd link <id> -t claude-code --json
sd unlink <id> -t claude-code --json

# Project workspace projection (--agent defaults to claude-code when omitted)
sd link <id> -t /abs/path/to/repo --agent cursor --json
sd unlink <id> -t /abs/path/to/repo --agent cursor --json
sd unlink <id> --path /abs/path/to/repo/.cursor/skills/<id> --json
```

Linking to a workspace path automatically registers that workspace in `manifest.toml`. Pass `--copy` (`prefer_copy: true`) only when symlinks/junctions are unavailable or explicitly requested.

### Workspaces

```bash
sd workspace list --json
sd workspace add /abs/path/to/repo --name "my-app" --json
sd workspace remove /abs/path/to/repo --json   # unregisters only; project files stay
```

### Scan, adopt, track & merge

```bash
sd scan --json                                # read-only discovery of unmanaged skills
sd adopt <path> --json                        # move into store + replace original with link
sd adopt <path> --id <custom-id> --json       # override canonical ID
sd adopt <path> --allow-rename --json         # auto-suffix ID on collision
sd adopt --all --json                         # adopt all safe skills + auto-merge identical duplicates
sd track <path> --json                        # index in place without moving files
sd merge <path> --json                        # replace identical duplicate with link (backup in ~/.skilldeck/backups/)
sd merge <path> --force --json                # only after user chooses library version over a differing copy
```

Adoption rolls back automatically if creating the replacement link fails. Merged duplicates are moved to `~/.skilldeck/backups/<UTC-stamp>/<agent>/`, never deleted.

### Update & remove

```bash
sd update <id> --json        # git-sourced skills only; replaces store dir and re-syncs copy projections
sd remove <id> --yes --json  # unlinks all projections and removes canonical store copy
```

- `sd update` replaces `~/.skilldeck/store/<id>/` wholesale and overwrites any local modifications made inside the store copy. Warn the user if they keep local edits in that skill.
- `sd remove` deletes canonical store files (`git`, `local-adopted`, `scaffolded`) irreversibly once unlinked; `local-tracked` source files are preserved. Inspect the skill and get explicit user confirmation before removing.

### Scaffold & validate

```bash
sd scaffold <name> -d "<when-to-trigger description>" --tag <tag> -t claude-code --json
sd scaffold <name> -d "<description>" --output /abs/path/to/repo/.claude/skills --json
```

Passing `--output <dir>` scaffolds under `<dir>` and tracks the skill in place (`local-tracked`). Always validate after creating or editing any `SKILL.md` using MCP `validate_skill` or `sd inspect <id> --json` / `sd doctor --json`.

### Health check & safe repair (`doctor`)

```bash
sd doctor --json
sd doctor --fix --json
sd doctor --fix --issue <issue-id> --json
```

Audits missing store dirs, broken/missing/wrong-target links, link conflicts, copy drift, store hash drift, name collisions, invalid frontmatter, and unmanaged duplicates. `--fix` repairs only safe auto-fixable issues (including auto-merging byte-identical duplicates into backups) and never deletes unmanaged directories.

## Typical workflows

### "What skills do I have?" / "Where is skill X enabled?"

1. Run `list_skills` or `sd list --json` (filter with `agent_id` / `--agent` or `workspace` / `--workspace` if scoped).
2. For one skill's exact projection paths, link health, and bundled files, run `inspect_skill` or `sd inspect <id> --json`.

### "Install skill X for Claude Code / Codex"

1. Run `install_skill` or `sd add <source> -t claude-code -t codex --yes --json` (add `--skill <id>` / `selected_ids` for multi-skill repos).
2. Run `inspect_skill` or `sd inspect <id> --json` to verify projections are `ok` and frontmatter has no errors.

### "Add skill X to this repo for Cursor"

1. Check whether `X` is already in the library (`search_skills` / `sd search`). Install it first if missing (without global targets unless asked).
2. Link it to the repo with `enable_skill` (`target: "<abs-repo-path>", agent_id: "cursor"`) or `sd link <id> -t <abs-repo-path> --agent cursor --json`.

### "Manage a skill committed in this Git repo without moving it"

1. Run `adopt_skill` (`mode: "track"`) or `sd track <path> --json`.
2. Link it to additional agents if requested; its canonical files remain in the repo.

### "Clean up scattered skills and duplicates across my agents"

1. Run `sd scan --json` and summarize findings: new skills, identical duplicates (`duplicate: true`), differing copies (`has_conflict: true, duplicate: false`), and existing symlinks (`is_link: true`).
2. After confirmation, run `sd adopt --all --json` to adopt new skills and merge identical duplicates safely.
3. For differing copies, present both options (`sd merge <path> --force` to keep library version with backup, or `sd adopt <path> --allow-rename` to keep both) and apply only what the user picks.

### "Why isn't skill X showing up in Agent Y?"

1. Run `sd agents --json` to verify the agent's detected status and primary global skills directory.
2. Run `sd inspect <id> --json` to verify there is a projection for that agent/workspace and check `status` (`ok`, `broken`, `missing`, `drifted`, `conflict`).
3. Run `sd doctor --json` to catch broken links, copy drift, or invalid `SKILL.md` frontmatter, then run `sd doctor --fix --json` for safe repairs.

## Pitfalls

- **Installed but missing from the agent** → `sd add` / `install_skill` without `--target` / `targets` only stores the skill; follow with `sd link` / `enable_skill`.
- **Hyphenated agent IDs** → use `claude-code` and `gemini-cli` (not `claude_code` or `gemini_cli`).
- **`sd doctor --json` exits `5` when errors exist** → stdout still contains the full JSON report; parse stdout rather than treating exit `5` as a command failure.
- **Symlink in an agent folder cannot be adopted directly** → adopt the real target directory or run `sd track <path>` in place.
- **Local edits overwritten by `sd update`** → `sd update` replaces the canonical store directory wholesale; warn before updating a customized skill.
- **Irreversible canonical delete on `sd remove`** → confirm with the user first; only `local-tracked` directories stay untouched on disk.
