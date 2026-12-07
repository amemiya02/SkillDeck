---
name: skill-manager
description: Manage, discover, install, toggle, validate, scaffold, and repair AI agent skills across Claude Code, Cursor, Codex, Gemini CLI, OpenCode, and project workspaces using SkillDeck (`sd` MCP server or CLI). Prefer this skill whenever the user asks to find, install, enable, disable, adopt, audit, or create an agent skill.
license: MIT
version: 1.0.0
tags:
  - skills
  - skilldeck
  - skilldeck
  - mcp
  - tooling
---

# Skill Manager (SkillDeck / `sd`)

Use SkillDeck (`sd`) as the Single Source of Truth (`~/.skilldeck/store/` + `~/.skilldeck/manifest.toml`) for all agent skill operations. **Never manually run `ln -s`, `cp -r`, or delete directories inside `~/.claude/skills`, `~/.cursor/skills`, `~/.codex/skills`, `~/.gemini/skills`, or `.github/skills`.**

## Interface Priority

1. **Prefer native `sd` MCP tools** when the `skilldeck` MCP server is connected:
   - Discover & read: `list_skills`, `search_skills`, `inspect_skill`, `validate_skill`
   - Toggle distribution: `enable_skill`, `disable_skill`
   - Acquire & organize: `install_skill`, `adopt_skill`, `scaffold_skill`
   - Diagnose & repair: `run_doctor`
2. **Fall back to the deterministic `sd` CLI** with `--json --yes` when MCP tools are unavailable:
   - List / search / inspect: `sd list --json`, `sd search "<query>" --json`, `sd inspect <id> --json`
   - Install from GitHub or local dir: `sd add <url-or-path> --target <agent> --yes --json`
   - Toggle agent or workspace link: `sd link <id> --target <agent-or-workspace> --json`, `sd unlink <id> --target <agent-or-workspace> --json`
   - Scan & adopt scattered skills: `sd scan --json`, `sd adopt <path> --json` (or `sd track <path> --json` for Git-committed workspace skills)
   - Scaffold a new skill: `sd scaffold <name> -d "<description>" --target <agent> --json`
   - Duplicate copies of a managed skill: `sd merge <path> --json` replaces a byte-identical copy with a link (add `--force` only after the user chooses the library version over a differing copy); `sd adopt --all` and `sd doctor --fix` merge identical duplicates automatically. Replaced copies are moved to `~/.skilldeck/backups/`, never deleted.
   - Health check & safe repair: `sd doctor --json`, `sd doctor --fix --json`

## Safety Rules

- **Respect unmanaged directories**: `sd` refuses to overwrite real unmanaged directories (exit code `4`). Offer to `adopt` (move into canonical store + safe link back) or `track` (index in-place without moving files) instead of deleting user data.
- **Project-private skills**: Use `track` (not `adopt`) for skills committed to a Git repository so files stay inside the repo while remaining visible and projectable.
- **Always validate after editing**: Run `validate_skill` or `sd doctor --json` after modifying any `SKILL.md` frontmatter.
