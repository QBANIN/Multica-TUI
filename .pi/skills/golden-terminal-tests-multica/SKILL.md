---
name: golden-terminal-tests-multica
description: "Verify Multica-TUI screens with fast golden renders and tuios.dev/shot instead of pty: cell-buffer frames, golden files at 120x35/80x24/40x20/dumb, -update regeneration, single final smoke. Use when changing any View/layout, adding a loom/tml screen, or testing TUI rendering."
---

# Golden terminal tests in Multica-TUI

Source of truth: `AGENTS.md` ("Tests: fast by default, pty only as a final
smoke") + `internal/tui/{cells,shot}_test.go` + `testdata/golden/`.

## Default loop (fast, no pty)

```sh
go test ./... -timeout 60s   # must be green in seconds
go vet ./...
```

Unit/render tests only: drive `Update`/`View`, compare against
`internal/tui/testdata/golden/*.txt`. Regenerate after an intentional
layout change only:

```sh
go test ./internal/tui/ -run TestConfigGolden -update
```

Then inspect the diff: a golden diff is the review surface. Never accept
`-update` blindly, never hand-edit goldens.

## Render path under test

- Boxed screens: `cellBuf` in `cells.go` (tcell cell buffer) → ANSI.
  Truncate before styling; true corners; bottom border wins when short.
- loom screens: persistent `*loom.Surface`, `Patch`/`Set` on `<state>`.
- `tuios.dev/shot` is **test-only**: convert `cellBuf` → `shot.Grid`
  (`shot_test.go: shotGrid`), assert `shot.RenderText` / `shot.RenderANSI`.
  Do not import `shot` in production code.

## Coverage matrix

Cover the sizes/depths already in `testdata/golden/`: `120x35`, `80x24`,
`40x20`, plus `80x24-dumb` (`TERM=dumb` / `NO_COLOR` → ASCII depth) and
edge sizes like `39x18`. Missing golden = `t.Fatalf("missing golden …
(run with -update)")`, not a skip.

## pty/tmux — final smoke only

One run per PR, `timeout 10s scripts/smoke.sh` (skips cleanly without
tmux), record the result in the PR comment. Never loop pty/tmux to
diagnose; diagnose via unit tests. Developer adds/refreshes goldens for
layout changes; Tester verifies `go test -timeout 60s ./...` + the PR's
single smoke result, not by re-running pty repeatedly.
