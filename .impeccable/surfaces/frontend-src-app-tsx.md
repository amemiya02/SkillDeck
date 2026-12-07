---
version: 1
slug: "frontend-src-app-tsx"
primary_target: "frontend/src/App.tsx"
related_targets: ["frontend/src/components"]
---

# Surface: SkillDeck desktop workbench

Scope: the whole Wails desktop window (frontend/src/App.tsx and its components). Visitor mode: Operate.

Audience/job: a solo developer with several AI coding agents manages one skill library along the loop scattered → managed → projected. Daily actions: find a skill, toggle which agents it is linked into, triage scattered skills, install, repair with Doctor.

Constraints: native macOS feel (inset traffic lights, 52px titlebar zone that is a drag region), light and dark themes following the system, keyboard-first (Cmd+K, j/k, /, Cmd+I), real agent brand marks (Simple Icons, CC0; Codex gets a drawn glyph because OpenAI's mark is not distributed), no toy look.

## Direction contract

THESIS: A wayfinding identity program for agents. Every agent owns one hue in a strict system, so a skill's projections read as a band of colour you can scan down 864 rows. Refuses the grey three-pane utility with one blue accent.

OWN-WORLD: Cool silver-blue neutrals snapped to one tonal ramp (sidebar a step darker than content), ink near-black, selection blue. Six agent hues (Claude terracotta, Cursor graphite, Codex green, Gemini blue-violet, OpenCode violet, Copilot amber) used only to mean an agent. State colours (amber warn, red error, green ok) only mean state. One system grotesque at a fixed 11/12/13/15/17 scale, tabular figures, hairline 1px rules, 6-10px radii, native switches and segmented controls.

STORY: The user sees at once how many skills are scattered, managed, and linked; picks a skill; sees and flips exactly where it is linked; resolves scattered and Doctor issues from the same window.

FIRST VIEWPORT: Left source-list sidebar under the traffic lights (brand mark, Library: All skills / Scattered / Doctor with counts; Agents with real marks on hue chips and link counts; Workspaces). Centre: toolbar (title, count, source segmented control, filter, Install). Below it, a pipeline strip (Scattered → Managed → Linked → Doctor), then a dense skill table whose "Linked into" column is the agent-hue projection band. Right: inspector with one switch per agent in that agent's hue, link mode and drift state per row, source and files below.

FORM: Wayfinding Identity Program (Aicher-style colour-coded identity), position 3 of 7 grounded candidates. seed:9de9f76f684efefb. Signature move: the projection band, agent hues drawn to scale in every skill row and repeated in the inspector switches and sidebar chips.

FINISH: unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance
