---
name: tuios-loom-multica
description: "Multica-TUI rendering with tuios.dev/loom, tml, swatch and shot on Bubble Tea v1: persistent loom.Surface, state patches, roles/depth, fallback and window registry. Use when writing, reviewing or designing any list, detail, chat, config, plan, chrome or help screen in internal/tui."
---

# tuios loom/tml in Multica-TUI

Source of truth: `go.mod` + `AGENTS.md` + `internal/tui/loom*.go`. Upstream:
github.com/Gaurav-Gosain/tuios (`loom/`, `tml/`, `shot/`, `swatch/` READMEs).

## Pinned, do not drift

- Bubble Tea **v1.3.11** stays. Do NOT migrate to `charm.land/bubbletea/v2`,
  `vt` or `pkg/tuios` without a separate issue with its own justification.
- Exact pins: `loom v0.2.2`, `tml v0.1.1`, `swatch v0.1.1`,
  `shot v0.2.1` (test-only). A bump = separate PR with a golden diff.
- Host (Bubble Tea `Model`) owns cursor, keys, mouse, offset and focus.
  loom draws only. `loom v0.2.2` has no public `Surface.Rect(id)` —
  hit-testing uses the `windowRegistry` in `windows.go` (`layout()` recomputes
  every rect from w/h + band on each View), never ad-hoc `bodyTop()` math.

## Two patterns, pick one

1. **Ephemeral rows** (`loomRowsBody`, `loom.go`): build a `<tml>` string
   from `[]loomRow`, `tml.Check`, `loom.New`, `Render(width, height).Render()`.
   On any `tml.Check`/`loom.New` error or problem, return `fallback()` —
   View must never blank.
2. **Persistent surface** (list/detail/chat/config/plan/chrome/help):
   one `*loom.Surface` per screen, held in a pointer (`loomSurface` /
   `loomBlockSurface`) because Bubble Tea copies `Model` by value.
   Rows/cursor live in `<state>`; expand with `each="state.rows" as="r"`,
   update with `Patch`/`Set` — never rebuild the document + `tml.Check` +
   `loom.New` per frame. Cache the last patched visible window key.

## TML

- Strict XML subset, stdlib only, no code runs from a document.
  `tml.Check(src, nil)` → validate; problems name the fix.
- Components used: `<col>`, `<row>`, `<text role=… w="fill">`, `<modal>`,
  `<state>`, `each`/`if`/`{state.path}` bindings. Roles: `accent`, `dim`,
  `success`, `error`, `warning`, `info` (see `statusRole`/`priorityRole`).
- Breakpoints (host-side): `<80` ID+title+status glyph only, `>=80`
  +status/priority, `>=120` +assignee/updated (`>=200` matches `>=120`).
  `loomRowsBody` is the shared list path; `view.width` drop rules are
  host-owned, collapse is main-only.
- Escape all interpolated text (`xmlEscape`); `<state>` JSON structs, not maps
  (deterministic sync key).

## Depth / palette

- `loomDepth(os.LookupEnv)`: first match wins; `NO_COLOR` / `TERM=dumb`
  → ASCII depth, colour → rounded borders. Re-check depth on each View;
  on change call `surf.SetPalette(loomPalette())` (no error in v0.2.2).
- Palette: static `swatch` `termconfig` only, `loom.DefaultPalette`
  fallback. `swatch.Watch`/Omarchy live theme is NOT used. Dumb hosts
  pin ASCII via `lockDumbDepth`.

## Boxed screens (not loom)

`internal/tui/cells.go`: paint into a `tcell` (`gdamore/tcell/v2`) cell
buffer, truncate plain text first, style contiguous runs only (no split
escapes, no orphan border cells), bottom border wins on short terminals,
full repaint on resize. See `golden-terminal-tests` for verifying it.
