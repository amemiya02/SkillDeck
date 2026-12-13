# SkillDeck — Brand & Logo Guidelines

> Compact usage specification for the **Forward Fan** identity system. Use vector masters (`masters/*.svg`) wherever supported; use raster PNGs (`exports/png/`) only when SVG is not accepted.

## 1. The Mark

- **Core idea**: One canonical 45°-chamfered skill card (`~/.skilldeck/store/`) fans cleanly forward at exact **0° / 15° / 30°** angles across uniform negative-space channels — symbolizing one source of truth projected safely into multiple AI coding agents.
- **Craft details**:
  - Exact angles (`0°`, `15°`, `30°`, `45°` upper-right SD-card chamfer), consistent `r = 8` outer corners on a `256 × 256` canvas, zero overlapping strokes, zero drop shadows or gradients.
  - Custom outlined wordmark derived from **Inter Medium** (SIL OFL 1.1) with logo-scale optical kerning and a subtle **45° upper-right chamfered `i`-tittle** echoing the canonical card. Zero live `<text>` in any master file.
- **Approved versions**:
  - **Horizontal lockup** (primary): `masters/skilldeck-logo-horizontal-color.svg` · `-on-dark.svg` · `-black.svg` · `-white.svg`
  - **Stacked lockup**: `masters/skilldeck-logo-stacked-color.svg` · `-on-dark.svg` · `-black.svg` · `-white.svg`
  - **Symbol only**: `masters/skilldeck-symbol-color.svg` · `-on-dark.svg` · `-black.svg` · `-white.svg` · `-mono-steel.svg`
  - **Small-size optical cut (16–24 px)**: `masters/skilldeck-symbol-small.svg` · `-small-on-dark.svg` (wider `22u` channels; embedded in `frontend/src/components/Logo.tsx`)
  - **Wordmark only**: `masters/skilldeck-wordmark-ink.svg` · `-black.svg` · `-white.svg`
  - **App & web icons**: `cmd/desktop/appicon.svg` (`1024 × 1024` macOS HIG tile) · `docs/brand/web-icons/`

## 2. Clear Space

Keep an unobstructed clear zone of at least **`1 × c`** around all four sides of the logo, where **`c`** equals the width of the canonical front card in the symbol (approximately `0.32 ×` symbol height, or the cap height of `SkillDeck` in the horizontal lockup). The clear zone always scales proportionally with the logo.

## 3. Minimum Sizes

| Version | Screen | Print | Notes |
|---|---|---|---|
| Horizontal lockup | `110 px` wide | `28 mm` wide | Below `110 px`, switch to symbol-only |
| Stacked lockup | `72 px` wide | `20 mm` wide | Best for square cards, splash screens, social |
| Symbol (standard) | `28 px` tall | `8 mm` tall | Use `skilldeck-symbol-*.svg` |
| Symbol (small cut) | `16 px` tall | `5 mm` tall | Use `skilldeck-symbol-small*.svg` or `web-icons/favicon.svg` |

## 4. Colour Palette

SkillDeck's palette uses **one neutral (Graphite Ink)** and **one brand hue (Deck Steel Blue)** stepped in flat tonal progression so every card remains clearly separated even in greyscale and colour-blind vision.

### Light-surface palette (primary on white / `#F4F6F8`)
| Role | Name | HEX | RGB | CMYK (approx.) | Pantone (approx.) | Contrast on `#FFFFFF` |
|---|---|---|---|---|---|---|
| Card 1 & Wordmark | Graphite Ink | `#16191C` | `22, 25, 28` | `80, 70, 65, 82` | Black 6 C | `17.65 : 1` |
| Card 2 (Projection 1) | Deck Steel | `#1A72B3` | `26, 114, 179` | `86, 44, 6, 0` | 2174 C | `5.12 : 1` |
| Card 3 (Projection 2) | Horizon Steel | `#4A8FC4` | `74, 143, 196` | `68, 30, 3, 0` | 2171 C | `3.49 : 1` |

### Dark-surface palette (on `#16191C` macOS app tile / dark UI)
| Role | Name | HEX | RGB | Contrast on `#16191C` |
|---|---|---|---|---|
| Card 1 & Wordmark | Silver White | `#EEF1F4` | `238, 241, 244` | `15.57 : 1` |
| Card 2 (Projection 1) | Sky Steel | `#54A6E6` | `84, 166, 230` | `6.70 : 1` |
| Card 3 (Projection 2) | Deep Steel | `#2D70A6` | `45, 112, 166` | `3.34 : 1` |

*(Pantone & CMYK values are digital approximations; verify against a physical Pantone Solid Coated swatch book before offset print production.)*

### Approved Background Pairings
- **White / light neutral (`#FFFFFF`, `#F4F6F8`, `#E6EBEF`)**: `*-color.svg`, `*-ink.svg`, or `*-black.svg`.
- **Dark neutral (`#111417`, `#16191C`, `#1A1E22`)**: `*-on-dark.svg` or `*-white.svg` (irradiation-thinned by `1.6u` per edge so white on dark matches the visual weight of black on white).
- **Photography or busy backgrounds**: place the dark-tile icon (`appicon.svg` / `web-icons/skilldeck-app-icon.svg`) or use `*-white.svg` over a dark scrim.

## 5. Typography

- **Logo wordmark**: Custom outlined **Inter Medium** (SIL Open Font License 1.1) — never recreate the lockup by typing plain text.
- **Product UI & documentation**: Native system grotesque stack (`-apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI Variable", system-ui, sans-serif`) for UI copy; `ui-monospace, "SF Mono", Menlo, Consolas, monospace` for paths, commands, and `SKILL.md` code blocks.
- **Marketing / web headlines (optional)**: **Inter** (Medium `500` / SemiBold `600`, SIL OFL 1.1).

## 6. Usage Don'ts

- Do not stretch, skew, rotate, or change the `0° / 15° / 30°` blade angles.
- Do not recolour individual cards with third-party AI agent colours inside the brand logo (agent colours belong exclusively to the UI projection band).
- Do not add drop shadows, outer glows, bevels, gradients, or strokes to the flat master artwork.
- Do not close or narrow the negative-space channels between the three cards.
- Do not rearrange or rescale the symbol relative to the wordmark in a lockup.
- Do not place the light-surface `#16191C` logo on dark backgrounds, or the `#EEF1F4` dark-surface symbol directly on white without the `#16191C` tile.

## 7. File Map & Handover Notes

| Path | Purpose |
|---|---|
| `cmd/desktop/appicon.svg` & `appicon.png` | `1024 × 1024` macOS Dock / DMG app icon source & embedded raster (transparent corners verified by `TestAppIconHasTransparentCorners`) |
| `docs/assets/logo.png` | `256 × 256` README hero icon |
| `frontend/src/components/Logo.tsx` | Inline React `LogoMark` using the `16–24 px` small-size cut and CSS theme tokens (`--logo-card-1/2/3`) |
| `frontend/public/favicon.svg` & `favicon.ico` | Browser-mode (`--web`) favicons |
| `docs/brand/masters/` | Production pure-vector SVGs (`svg_audit.py` `100/100` on all symbols & `appicon.svg`, zero live `<text>`) |
| `docs/brand/exports/png/` | High-resolution transparent PNGs (`1024 px` symbols/app icon, `1200 px` horizontal & `1024 px` stacked lockups) |
| `docs/brand/web-icons/` | Complete web/PWA icon bundle (`favicon.ico`, `16/32/48/180/192/512`, `maskable-512`, `site.webmanifest`, `head-snippet.html`) |
| `docs/brand/presentation-board.html` | Interactive presentation board with software mockups (README, App Icon, Website, Terminal, Sticker, Social) |

**Open items before public brand registration**:
1. Run an official trademark database check (USPTO / EUIPO / CNIPA) and reverse-image search — automated design tools cannot grant legal trademark clearance.
2. Verify CMYK / Pantone matches physically if producing printed stickers or apparel.
