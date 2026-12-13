# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

(Rendered inside a Wails v3 native window on macOS, Windows, and Linux; also served in a browser via `skilldeck-desktop --web`. The macOS window uses a transparent, full-size-content titlebar with inset traffic lights.)

## Users

A solo developer who runs several AI coding agents on one machine (Claude Code, Cursor, Codex, Gemini CLI, OpenCode, GitHub Copilot) and has accumulated agent skills scattered across each agent's directories and project repos. They want one place that owns their skill library.

## Product Purpose

SkillDeck keeps one canonical copy of every skill in `~/.skilldeck/store/` and projects it into each agent and workspace via symlink, NTFS junction, or copy. Success means the developer's skills live in one place and are linked exactly where they want them, without ever losing or silently clobbering a file.

## Positioning

One engine behind three equal frontends: a deterministic CLI (`sd`), a native MCP server (`sd mcp`) that lets the agents themselves manage skills, and this desktop workbench. Changes from any of them show up live in the others. Destructive-action guardrails are structural: unmanaged directories are never overwritten or deleted.

## Operating Context

The core loop is one flow: **scattered → managed → projected**.
1. Triage: scan the agents' directories and registered workspaces, find scattered skills (the first real run found 864), then Adopt each (move into the store and link back) or Track in place (leave a Git-committed project skill untouched).
2. Manage: inspect, search, and filter the library by source (git, adopted, tracked, created), read the SKILL.md and its files.
3. Project: toggle which agents and workspaces each skill is linked into.
Supporting jobs: install from a GitHub URL or local folder (including drag-and-drop), scaffold a new skill, run Doctor to repair broken links and drift, and edit settings and custom agents.

## Capabilities and Constraints

- Same capabilities in the CLI, MCP, and the GUI; GUI actions call `SkillService` (Wails bindings, or `/api/*` in web mode).
- Light and dark themes, following the system by default (user can override).
- Keyboard-first: Cmd/Ctrl+K command palette, j/k and arrow navigation, `/` focuses the filter, Cmd/Ctrl+I opens install.
- Agent identification uses each agent's real brand mark (nominative use, via Simple Icons where available; OpenCode gets a drawn glyph).
- Pure Go core; the frontend is React + TypeScript + Tailwind v4 + Radix, built with Vite and embedded into the binary.

## Brand Commitments

- Name: SkillDeck (CLI binary `sd`; earlier working name SkillDeck). The mark (Forward Fan) is a 45°-chamfered canonical skill card fanning forward at 0° / 15° / 30° across crisp negative-space channels in Graphite Ink and Deck Steel Blue.
- Must feel like a native macOS tool that sits naturally next to Finder, Xcode, and Raycast, not like a web page in a window.
- Serious developer tool: no toy or gamified look, no playful illustration.

## Evidence on Hand

- Real local data: the user's machine has 864 scattered skills and 6 detected agents. No usage metrics, testimonials, or user counts exist; none should be invented.

## Product Principles

1. Safety is visible: show what will be moved, linked, or left untouched before it happens.
2. One flow, not six screens: scattered → managed → projected is the main path.
3. Keyboard first, pointer welcome.
4. Native before novel: platform conventions win over invented affordances.
5. The tool disappears into the task.
