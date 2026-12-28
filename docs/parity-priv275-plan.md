# PRIV-275 — plan parytetu WebUI/TUI (agents, squads, runs, chat, runtimes, skills, autopilots, apps)

Audyt: CZĘŚCIOWO (18 TAK / 14 CZĘŚCIOWO / 6 BRAK z 38). API w `internal/api/`
miała większość metod — braki były głównie wiringiem i ekranami.

## P0
- [x] Apps martwy w prod: `WithApps(...)` w `applyClientAt` (`internal/tui/run.go`) —
      brakowało go (wiring był tylko w testach).
- [x] Schedule trigger autopilota: formularz `s` (cron, timezone, label) →
      `CreateAutopilotTrigger{Kind: "schedule"}`.
- [x] Run: `c` cancel / `R` rerun na ekranie run (`CancelTask` / `RerunIssue`).

## P1
- [x] Autopilot: `p` pause/resume (`UpdateAutopilotRequest.Status`).
- [x] Skill: edytor plików (`path | content`, jeden/wers) + `visibility`
      (`V`, `workspace`/`private`) w formularzu; `visible_to` w detalu.
- [x] Runtime: `n` connect remote (upstream: brak POST create — runtime
      rejestruje się przy `multica daemon start`; ekran pokazuje komendy
      install/start/status/logs) + tekstowa heatmapa dzienna usage.
- [x] Agent: zakładki Channels (instalacje per agent z `extrasFn.Channels`)
      i Access (edycja `visibility` + `permission_mode`); `x` cancel run
      na Activity.

## Pozostałe (świadomie poza tym PR-em)
- Chat: wakeup rules editor, quick actions, voice.
- Squads: handoff sections, import squad.
- Agent create AI-builder / manual page; runtime profiles.
- Złote pliki: bez zmian layoutu głównego (nowe ekrany testowane asercyjnie).

## Weryfikacja
- `go test ./... -count=1` — zielone (internal/tui 61.8s: powolne, istniejące
  testy drain/tick; nowe testy `TestParity275*` < 1s).
- `go vet ./...` — czyste.
- `scripts/smoke.sh` — tmux nieobecny, skip.
