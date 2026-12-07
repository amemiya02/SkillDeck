<div align="center">

<img src="docs/assets/logo.png" width="112" alt="SkillDeck logo" />

# SkillDeck

**One library for every AI agent skill.**
Find the skills scattered across Claude Code, Cursor, Codex, Gemini CLI, OpenCode and GitHub Copilot,<br />
keep one canonical copy of each, and link it into every agent that needs it.

[![CI](https://github.com/amemiya02/SkillDeck/actions/workflows/ci.yml/badge.svg)](https://github.com/amemiya02/SkillDeck/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/amemiya02/SkillDeck?include_prereleases&sort=semver&label=release)](https://github.com/amemiya02/SkillDeck/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/amemiya02/SkillDeck?logo=go&logoColor=white)](go.mod)
[![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-4f5fd6)](#install)
[![MCP](https://img.shields.io/badge/MCP-server%20included-23885a)](#use-it-from-your-agents-mcp)

English · [简体中文](README.zh-CN.md)

<img src="docs/assets/screenshot-dark.png" alt="SkillDeck desktop app: the skill library with one coloured segment per agent link" />

</div>

## Why SkillDeck

Every coding agent keeps its own skills folder. Install the same skill in three agents and you end up with three copies that slowly drift apart, plus a pile of near-duplicates nobody remembers adopting.

SkillDeck fixes that with one rule: **each skill lives once, in `~/.skilldeck/store/`, and agents get a link to it.**

- **Find everything.** One scan covers the global skill folders of every supported agent, your registered workspaces, and any extra paths you add.
- **Collapse duplicates.** Copies that are byte-identical to the library version are replaced with links in one click. Copies that differ are shown side by side, so you choose which version wins. Every replaced copy is moved to `~/.skilldeck/backups/`, never deleted.
- **Link anywhere.** Turn a skill on for an agent and SkillDeck creates a symlink (an unprivileged NTFS junction on Windows, or a hash-tracked copy where links aren't possible).
- **Stay healthy.** Doctor finds broken links, copies that have drifted, name collisions and invalid `SKILL.md` frontmatter, and safely repairs whatever can be fixed automatically.
- **Never lose work.** The linker refuses to overwrite or delete anything it doesn't manage, and an adoption that fails partway is rolled back.

## Features

| | |
| --- | --- |
| 🗂 **Library** | Every managed skill, with a coloured strip showing which agents it's linked into. Click a segment to link or unlink. |
| 🔎 **Scattered** | Unmanaged skills grouped by agent: **Adopt** them, **Track in place** (for Git-committed project skills), or merge duplicates. |
| 🩺 **Doctor** | Health audit with one-click safe repairs. The CLI and MCP server share the same engine. |
| ⬇️ **Install** | Install from a GitHub repo, a subdirectory URL, or a local folder, then link to the agents you choose. |
| 🧩 **Workspaces** | Link skills into a single project's `.claude/skills`, `.cursor/skills`, and so on, instead of globally. |
| 🔄 **Updates** | The desktop app checks GitHub Releases, verifies the SHA-256 checksum, installs the new build and restarts. |
| 🌐 **Languages** | English and Simplified Chinese, following your system language or set in Settings. |
| ⌨️ **Keyboard-first** | `⌘K` quick jump, `/` filter, `j`/`k` to move, `⌘I` install, `⌘N` new skill. |

<table>
  <tr>
    <td><img src="docs/assets/screenshot-light.png" alt="Library in light mode" /></td>
    <td><img src="docs/assets/screenshot-doctor.png" alt="Doctor merging duplicate copies" /></td>
  </tr>
</table>

## Install

### Download

Prebuilt binaries for macOS (Apple silicon and Intel), Windows and Linux are attached to each [GitHub Release](https://github.com/amemiya02/SkillDeck/releases):

- `SkillDeck_<version>_macOS_<arm64|x64>.dmg`: open it and drag SkillDeck to Applications. The app is not notarized yet, so on first launch go to System Settings → Privacy & Security and click **Open Anyway**.
- `skilldeck-desktop_<version>_<os>_<arch>`: the desktop app as a bare binary (Windows, Linux, macOS). It keeps itself up to date.
- `skilldeck_<version>_<os>_<arch>`: the `sd` CLI and MCP server, a single static binary.

### Build from source

Requires Go 1.26+, Node 22+ and pnpm 10+.

```bash
git clone https://github.com/amemiya02/SkillDeck.git && cd SkillDeck

CGO_ENABLED=0 go build -o bin/sd ./cmd/sd          # CLI + MCP server (no CGO)
(cd frontend && pnpm install && pnpm build)         # the desktop app embeds frontend/dist
go build -o bin/skilldeck-desktop ./cmd/desktop

./bin/skilldeck-desktop                             # native window
./bin/skilldeck-desktop --web                       # or browser mode at http://127.0.0.1:47321
```

On Linux the desktop build also needs `libgtk-4-dev`, `libwebkitgtk-6.0-dev` and `libsoup-3.0-dev`.

## Quick start

1. **Open SkillDeck → Scattered.** Click **Adopt all safe**. New skills move into the library with a link left behind, and identical duplicates become links.
2. **Doctor.** Click **Auto-fix safe**. For copies that differ from the library, pick **Use library version** (the copy is backed up) or adopt it under a new ID.
3. **Library.** Click the coloured segments to decide which agent gets which skill.

The same flow from the terminal:

```bash
sd scan                          # list unmanaged skills
sd adopt --all                   # adopt new skills, merge identical duplicates
sd merge ~/.codex/skills/pdf     # replace one duplicate with a link (add --force if it differs)
sd link pdf -t cursor            # link a skill into another agent
sd doctor --fix                  # audit and safely repair
sd add https://github.com/owner/repo/tree/main/skills/my-skill -t claude-code
```

Every command supports `--json`, `--yes` and `--home <dir>`. Exit codes are stable so agents can script against them:

| Code | Meaning |
| --- | --- |
| `0` | Success |
| `1` | Runtime error |
| `2` | Usage error |
| `3` | Skill not found |
| `4` | Safety conflict (an unmanaged path is in the way) |
| `5` | `sd doctor` found errors |

## Use it from your agents (MCP)

`sd mcp` serves 10 typed tools over stdio: `list_skills`, `search_skills`, `inspect_skill`, `enable_skill`, `disable_skill`, `install_skill`, `adopt_skill`, `validate_skill`, `scaffold_skill` and `run_doctor`. Run `sd init` to install the bundled `skill-manager` skill, which teaches your agents to use them.

<details>
<summary>Claude Code · Cursor · generic MCP JSON</summary>

```json
{ "mcpServers": { "skilldeck": { "command": "sd", "args": ["mcp"] } } }
```
</details>

<details>
<summary>Codex (<code>~/.codex/config.toml</code>)</summary>

```toml
[mcp_servers.skilldeck]
command = "sd"
args = ["mcp"]
```
</details>

<details>
<summary>OpenCode (<code>opencode.json</code>)</summary>

```json
{ "mcp": { "skilldeck": { "type": "local", "command": ["sd", "mcp"], "enabled": true } } }
```
</details>

## How it works

```text
            ~/.skilldeck/store/<skill>/           one canonical copy
                        │
        ┌──────────┬────┴─────┬──────────┬──────────┐
        ▼          ▼          ▼          ▼          ▼
   ~/.claude/  ~/.cursor/  ~/.codex/  ~/.gemini/  ~/.agents/     symlink · junction · copy
    skills/     skills/     skills/    skills/     skills/
```

State lives in `~/.skilldeck/manifest.toml` (override with `SKILLDECK_HOME`). The engine in `internal/core` is shared by the CLI (`cmd/sd`), the MCP server (`internal/mcp`) and the Wails v3 desktop app (`cmd/desktop`). The desktop app watches the manifest, so changes made from the terminal or by an agent show up immediately. See [docs/architecture.md](docs/architecture.md) for the manifest schema and the safety guardrails.

## Development

```bash
go test -race ./...                                          # all Go tests
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...         # Windows junction code
(cd frontend && pnpm build)                                  # typecheck + bundle
wails3 generate bindings -ts -d frontend/bindings ./cmd/desktop   # after changing SkillService
```

For frontend work, run `./bin/skilldeck-desktop --web`, then `pnpm dev` in `frontend/`. Vite proxies `/api` to the Go server.

**Releasing:** push a `vX.Y.Z` tag. The [release workflow](.github/workflows/release.yml) builds the CLI with GoReleaser and the desktop app on each platform, uploads checksums, and publishes the release. That release is what the in-app updater picks up.

## Contributing

Issues and pull requests are welcome. Before opening a PR, run the commands under [Development](#development). Changes to the linker or store must keep the safety rules in [CLAUDE.md](CLAUDE.md#architecture): never overwrite or delete unmanaged paths, and roll back on failure.

Agent marks come from [Simple Icons](https://simpleicons.org) (CC0). The Codex glyph is an original drawing.
