# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

SkillDeck (module `github.com/skillx/skilldeck`, CLI binary `sd`) is an Agent Skill Manager: it keeps canonical skills in `~/.skilldeck/store/<id>/` (override with `SKILLDECK_HOME` or `--home`), records state in `~/.skilldeck/manifest.toml`, and projects skills into agent directories (Claude Code, Cursor, Codex, Gemini CLI, OpenCode, Copilot, custom) via symlink / NTFS junction / copy. `docs/architecture.md` holds the manifest schema and guardrail spec. Read it before changing `store` or `linker`.

## Commands

```bash
# CLI + MCP binary (must stay CGO-free)
CGO_ENABLED=0 go build -o bin/sd ./cmd/sd

# Desktop app: frontend must be built first (frontend/dist is go:embed'ed by frontend/assets.go)
(cd frontend && pnpm install && pnpm build)      # pnpm build = tsc -b && vite build (the only frontend typecheck)
go build -o bin/skilldeck-desktop ./cmd/desktop
./bin/skilldeck-desktop --web --addr 127.0.0.1:47321   # browser mode (HTTP + SSE), no native window

# Tests
go test -race ./...
go test -race ./internal/core/linker -run TestName   # single test
go test -race ./internal/... ./cmd/sd/...            # what goreleaser runs pre-release

# Windows cross-check (junction code in link_windows.go only compiles here)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build ./cmd/sd

# Regenerate TS bindings after changing exported methods/types on SkillService (cmd/desktop/service.go)
wails3 generate bindings -ts -d frontend/bindings ./cmd/desktop
```

Frontend dev: run `skilldeck-desktop --web` on :47321, then `pnpm dev` in `frontend/` (Vite on :5173 proxies `/api` to it).

`go.mod` requires Go 1.26.3. The README's "Go 1.24+" is out of date.

## Architecture

**One engine, three frontends.** Every behavior lives in `internal/core.Manager` (`internal/core/manager.go`), which composes the subpackages `store` (manifest + store I/O, atomic temp-file+fsync+rename writes), `linker` (projections + conflict guardrails), `parser` (SKILL.md frontmatter validation), `discovery` (scan / adopt / track-in-place), `fetcher` (GitHub tarball over HTTPS, falling back to the host `git` binary), and `doctor` (broken link / drift / collision repair). `internal/adapters` supplies the agent directory conventions (`AgentAdapter` presets plus `[[custom_agents]]` from the manifest). The frontends are thin wrappers around `Manager`:

- `cmd/sd`: cobra CLI (`root.go` sets up global flags and error handling, `commands.go` holds the subcommands). `classifyError` in `root.go` maps errors to semantic exit codes: `store.ErrSkillNotFound` → 3, `linker.IsConflict` → 4, usage errors → 2, doctor errors → 5. Keep that mapping intact when adding error paths, because agents script against it. Every command must honor `--json` and `--yes`.
- `sd mcp` → `internal/mcp/server.go`: typed MCP tools over stdio on the official `modelcontextprotocol/go-sdk`.
- `cmd/desktop`: `SkillService` (`service.go`) is the single API surface. In Wails mode it is bound as a Wails service, and the TS bindings in `frontend/bindings/` are generated from it. In `--web` mode, `webserver.go` exposes the same methods as `/api/*` JSON routes plus `/api/events` SSE. **A new SkillService method usually needs a webserver route, regenerated bindings, and both branches in `frontend/src/lib/api.ts`**, which switches between Wails bindings and HTTP via `isWailsDesktop()`.

**Live sync.** `cmd/desktop/watcher.go` watches the manifest/store with fsnotify (debounced). Mutations made from `sd` or MCP in other processes emit `skilldeck:changed` (a Wails event, or SSE in web mode), and the UI refetches. `e2e_sync_test.go` covers this end to end.

**Duplicates.** `discovery.Scan` marks an unmanaged dir `Duplicate` when it is byte-identical (`linker.HashDir`) to the managed skill whose ID it collides with. `discovery.Merge` moves such a dir to `~/.skilldeck/backups/<UTC stamp>/<agent>/` and links the managed skill in its place. Doctor marks identical duplicates auto-fixable; differing copies need `Force` (`sd merge --force`, "Use library version" in the UI). `AdoptAll` merges identical duplicates instead of skipping them.

**Updates.** `internal/updater` reads `releases/latest` of `amemiya02/SkillDeck`. When running inside a macOS `.app` bundle it picks `SkillDeck_<ver>_darwin_<arch>.app.tar.gz` (falling back to the bare binary archive if absent), verifies the sibling `.sha256` file, swaps the entire `.app` bundle (preserving `icon.icns`, `Info.plist`, and `_CodeSignature`), refreshes LaunchServices, and relaunches via `open -n`. Bare binaries on all OSes pick `skilldeck-desktop_<ver>_<os>_<arch>.tar.gz|zip` and swap only the executable. `.github/workflows/release.yml` (run on a `v*` tag) produces exactly those assets. Builds with a `-dev` version never self-update. The desktop version comes from `-X main.Version`.

**i18n.** The frontend uses `frontend/src/lib/i18n.tsx` (en + zh-CN, with no dependency). Add every new UI string to both dictionaries; TypeScript fails the build if a zh-CN key is missing.

**Safety invariants (do not weaken):** the linker never overwrites or deletes an unmanaged directory, file, or foreign link and returns `*linker.ConflictError` instead. The only exception is `Merge`, which moves a duplicate copy into backups and never deletes it. Removing a junction uses `RemoveDirectory`, never recursive delete. Adopt rolls back if relinking fails. `local-tracked` skills' files are never deleted. The fetcher enforces tar-slip, symlink-escape, file-count, and byte limits.

`internal/metaskill` embeds `SKILL.md` (the `skill-manager` meta-skill that `sd init` installs into detected agents). If you change CLI or MCP behavior, update that file to match.

Release: a `v*` tag runs `.github/workflows/release.yml`. GoReleaser builds `sd` with `-X main.Version`, a per-platform job builds and uploads the desktop app plus its checksums (Windows runs `build/windows/gen-syso.sh` to embed `cmd/desktop/appicon.ico`, the DPI manifest, and version metadata as a `.syso` resource; macOS runs `build/darwin/package.sh` for `.app.tar.gz` and `.dmg`), and the last job publishes the draft release. CI (`ci.yml`) runs the Go tests on all three OSes, the frontend build, and the desktop tests on macOS.
