# SkillX / SkillDeck Architecture & Data Model

## Overview

SkillX (working name `skilldeck`, CLI binary `sd`) is a pure-Go, zero-CGO cross-platform Agent Skill Manager with three first-class frontends sharing a single engine (`internal/core`):

1. **Deterministic CLI (`cmd/sd`)** — built with `cobra`, supporting `--json`, `--yes`, semantic exit codes, and automatic TTY detection.
2. **Native MCP Server (`sd mcp` / `internal/mcp`)** — built on the official `github.com/modelcontextprotocol/go-sdk` over `stdio`.
3. **Desktop Workbench (`cmd/desktop` + `frontend/`)** — Wails v3 application with live filesystem sync (`fsnotify`) so mutations from CLI or MCP agents reflect immediately in the UI.

## Single Source of Truth (SSOT)

All canonical skills live under `~/.skilldeck/` (overridable via `SKILLDECK_HOME`):

```text
~/.skilldeck/
├── manifest.toml        # Declarative state (schema_version = 1)
└── store/
    └── <skill-id>/
        ├── SKILL.md
        └── ...          # Bundled scripts, references, assets
```

### `manifest.toml` Data Model

- `schema_version`: Integer schema revision (`1`).
- `[settings]`: `default_link_mode` (`auto` | `symlink` | `junction` | `copy`) and `custom_scan_paths`.
- `[[custom_agents]]`: User-defined agent adapters (`id`, `display_name`, `global_dirs`, `project_rel_dirs`).
- `[[workspaces]]`: Registered project workspace roots (`path`, `name`, `added_at`).
- `[[skills]]`: Managed skill inventory (`id`, `name`, `description`, `source_type` = `git` | `local-adopted` | `local-tracked` | `scaffolded`, `source_url`, `source_subpath`, `source_ref`, `original_path`, `store_path`, `content_hash`, timestamps).
- `[[skills.projections]]`: Explicit projection bindings (`target_type` = `agent` | `workspace`, `target_id`, `agent_id`, `mode` = `symlink` | `junction` | `copy`, `target_path`, `content_hash`, `linked_at`).

Manifest writes are always atomic: serialized to a sibling temp file, fsynced, and renamed over `manifest.toml`.

## Cross-Platform Safe Linker (`internal/core/linker`)

| Platform | Default Projection | Mechanism | Fallback |
| --- | --- | --- | --- |
| macOS / Linux (`link_unix.go`) | `symlink` | `os.Symlink` | `copy` when explicitly configured |
| Windows (`link_windows.go`) | `junction` | Unprivileged NTFS Directory Junction via `golang.org/x/sys/windows` (`DeviceIoControl` + `FSCTL_SET_REPARSE_POINT`) | Automatic `copy` fallback for non-directory sources or non-NTFS volumes |

### Destructive-Action Guardrails
- `CreateLink` inspects destination paths via `os.Lstat` / reparse attributes first and returns a structured `*linker.ConflictError` rather than overwriting an unmanaged directory, file, or foreign link.
- `RemoveLink` verifies expected link mode and target before removing; on Windows junctions it calls `windows.RemoveDirectory` (never recursive deletion).
- `Adopt` moves a skill atomically (with hash-verified cross-device fallback) and rolls back immediately if replacement link creation fails.
- `RemoveSkill` never deletes files belonging to `local-tracked` skills.

## Remote Fetching Without CGO (`internal/core/fetcher`)

- **Public GitHub repositories**: Fetches tarballs over HTTPS (`codeload.github.com`) with strict zip-slip/tar-slip, file count, symlink escape, and byte limits.
- **Private / non-GitHub repositories**: Automatically falls back to invoking the host `git` binary with `GIT_TERMINAL_PROMPT=0` and bounded timeouts.
- **Multi-skill repositories**: Discovers every `SKILL.md` under the target repository or subpath, allowing preview and selective installation.
