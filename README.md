# SkillX (`skilldeck` / `sd`)

Cross-platform, lightweight **Agent Skill Manager** with a pure-Go core (`CGO_ENABLED=0`), deterministic CLI (`sd`), native MCP server (`sd mcp`), and a keyboard-first Wails v3 desktop workbench.

## Why SkillX

1. **Single Source of Truth (`~/.skilldeck/`)**: Stores canonical skills in `~/.skilldeck/store/<skill-id>/` and tracks declarative state + projection bindings in `~/.skilldeck/manifest.toml` (override with `SKILLDECK_HOME`).
2. **Cross-Platform Safe Linker**: Uses native symlinks on macOS/Linux and **unprivileged NTFS Directory Junctions** (`DeviceIoControl` / `FSCTL_SET_REPARSE_POINT`) on Windows, with automatic hash-tracked copy fallback and strict destructive-action guardrails that never silently overwrite or delete unmanaged directories.
3. **Unified Scattered Skill Management**: Scans global agent directories (Claude Code, Cursor, Codex, Gemini CLI, OpenCode, GitHub Copilot / Generic, plus custom adapters) and registered workspaces, letting you either **Adopt** (atomic move into store + safe link back) or **Track in place** (keep Git-committed project skills untouched).
4. **Agent-First & Human-First**: Shares one core engine across `sd` (`--json`, `--yes`, semantic exit codes), `sd mcp` (official `modelcontextprotocol/go-sdk` over `stdio`), an embedded `skill-manager` meta-skill (`sd init`), and a three-pane Wails v3 desktop app synced live via `fsnotify`.

---

## Architecture

```text
.
├── cmd/
│   ├── sd/              # Pure-Go standalone CLI + MCP server binary (CGO_ENABLED=0)
│   └── desktop/         # Wails v3 desktop app + --web local HTTP/SSE server mode
├── internal/
│   ├── core/
│   │   ├── store/       # Canonical store I/O & atomic manifest.toml persistence
│   │   ├── linker/      # Safe linking engine (link_unix.go / link_windows.go)
│   │   ├── parser/      # SKILL.md YAML frontmatter parser & validator
│   │   ├── discovery/   # Scattered skill scanner, Adopt & Track In-Place logic
│   │   ├── fetcher/     # Public GitHub HTTP tarball + private git CLI importer
│   │   └── doctor/      # Broken link, drift, collision & frontmatter repair engine
│   ├── adapters/        # Extensible AgentAdapter interface & built-in presets
│   ├── mcp/             # Official Go MCP SDK server & 10 typed tools
│   └── metaskill/       # Embedded skill-manager SKILL.md & bootstrap installer
├── frontend/            # Wails v3 React + TypeScript + Tailwind + Radix workbench
└── docs/                # Architecture and data model specs
```

See [docs/architecture.md](docs/architecture.md) for the full `manifest.toml` schema and guardrail specifications.

---

## Quick Start

### Build from Source

Prerequisites: Go 1.24+, Node 20+, pnpm 10+, and (for desktop binding regeneration) `wails3` (`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`).

```bash
# 1. Build the static pure-Go CLI + MCP binary (zero CGO)
CGO_ENABLED=0 go build -o bin/sd ./cmd/sd

# 2. Build the frontend and Wails v3 desktop app
(cd frontend && pnpm install && pnpm build)
go build -o bin/skillx-desktop ./cmd/desktop
```

### Bootstrap Your Agents

```bash
# Install the embedded skill-manager meta-skill to detected agents
./bin/sd init

# Scan for existing scattered skills across all installed agents
./bin/sd scan

# Adopt an existing unmanaged skill (moves to ~/.skilldeck/store and links back)
./bin/sd adopt ~/.claude/skills/my-skill

# Track a Git-committed project skill in place (files stay untouched)
./bin/sd track ./my-repo/.claude/skills/repo-skill

# Install from a GitHub repo, subdirectory URL, or local directory
./bin/sd add https://github.com/owner/repo/tree/main/skills/my-skill --target claude-code --target cursor

# Scaffold a new validated skill
./bin/sd scaffold api-audit -d "Review REST APIs for consistency" --target claude-code

# Audit and safely repair broken links or copy drift
./bin/sd doctor --fix

# Launch the desktop workbench (or local browser server mode)
./bin/skillx-desktop
./bin/skillx-desktop --web --addr 127.0.0.1:47321
```

---

## CLI Contract (`sd`)

All `sd` commands support `--json`, `--yes`, and `--home <dir>`. ANSI colors are automatically disabled when stdout is not a TTY or `NO_COLOR` is set.

| Exit Code | Meaning |
| --- | --- |
| `0` | Success |
| `1` | Runtime / unexpected error |
| `2` | Usage / invalid flag or argument |
| `3` | Resource not found |
| `4` | Safety conflict (e.g. unmanaged directory at target path) |
| `5` | `sd doctor` reported one or more errors |

---

## MCP Server Configuration (`sd mcp`)

SkillX exposes 10 structured MCP tools over `stdio`: `list_skills`, `search_skills`, `inspect_skill`, `enable_skill`, `disable_skill`, `install_skill`, `adopt_skill`, `validate_skill`, `scaffold_skill`, and `run_doctor`.

### Claude Code / Cursor / Generic MCP JSON

```json
{
  "mcpServers": {
    "skillx": {
      "command": "sd",
      "args": ["mcp"]
    }
  }
}
```

### Codex (`~/.codex/config.toml`)

```toml
[mcp_servers.skillx]
command = "sd"
args = ["mcp"]
```

### OpenCode (`opencode.json`)

```json
{
  "mcp": {
    "skillx": {
      "type": "local",
      "command": ["sd", "mcp"],
      "enabled": true
    }
  }
}
```

---

## Development & Verification

```bash
# Run full Go test suite with race detector
go test -race ./...

# Verify Windows cross-compilation (including NTFS Junction implementation)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/sd

# Regenerate Wails v3 TypeScript bindings after changing cmd/desktop/service.go
wails3 generate bindings -ts -d frontend/bindings ./cmd/desktop

# Run frontend typecheck + production bundle
(cd frontend && pnpm build)
```
