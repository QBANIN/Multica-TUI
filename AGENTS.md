# Agent instructions

## Tests: fast by default, pty only as a final smoke

- Default verification is fast unit/render tests only: `Update`/`View`
  and golden files (`internal/tui/testdata/golden/`, regenerate with
  `go test ./internal/tui/ -run TestConfigGolden -update`). No `pty`,
  `tmux`, or interactive process in the test loop.
- Run `go test ./... -timeout 60s` (plus `go vet ./...`); it must be
  green in seconds. Diagnose via unit tests, never by re-running pty.
- `pty`/`tmux` is only one final smoke run per PR, with `timeout 10s`
  (`scripts/smoke.sh` — skips cleanly when `tmux` is absent); record
  its result in the PR comment. Never put it in a loop.
- Developer: add/refresh goldens for layout changes. Tester: verify
  against `go test -timeout 60s ./...` and the PR's single smoke
  result, not by re-running pty repeatedly.

## Rendering

Boxed screens are drawn only by tuios `loom` (`Surface.Render`, `<modal>`
frames, role palettes): NO_COLOR/TERM=dumb drop colour only (mono
palette, `loom.Color16` with nil roles), frames stay Unicode `╭─╮`;
the host never picks `loom.ASCII` or draws `+-` borders. Bubble Tea owns
only Model/Update/keys.

## tuios / Bubble Tea v2 decision (PRIV-134)

Stay on Bubble Tea v1.3.11; `tuios.dev/shot` test-only for render
checks. Do not migrate to `charm.land/bubbletea/v2`, `vt` or
`pkg/tuios` without a separate issue with its own justification.
Loom/tml/swatch/shot are pinned exactly (loom v0.2.2, tml v0.1.1,
swatch v0.1.1, shot v0.2.1 test-only); bump = separate PR with golden
diff. List screens go through `loomRowsBody`; host owns cursor/keys/mouse.

## Handoff (PRIV-263)

One dispatch per handoff: `assign` once (last action, only when the
assignee changes) **or** one mention — never both, never "precz i z
powrotem". `assign` cancels existing runs ("Cancelled by …" = last
assigner). Full rule: `docs/handoff.md`.
