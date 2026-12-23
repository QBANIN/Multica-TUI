# multica (TUI)

Terminal UI client for [Multica](https://github.com/multica-ai/multica) — the team workspace for coding agents.

This repository is a **console / TUI version** of Multica: issues, agents, squads, projects, chat and runs, usable from the terminal instead of the web / desktop app. It is a separate client for the same Multica server (cloud or self-hosted) — not a fork of the web UI.

## Stack (decided)

- **Go** — same language as the Multica server and `multica` CLI (`server/` in upstream).
- **Bubble Tea + Bubbles + Lipgloss** (Charm) for the interactive TUI; **Cobra** for subcommands / flags / non-interactive mode.
- Talks to Multica through its API (and, where practical, reuses the `multica` CLI contract). No new backend, no database of its own.

## Scope

- Workspaces, projects, issues (list / detail / create / update / comments), agents & squads, runs/activity, chat — keyboard-first, mouse optional.
- Safe defaults: confirmation for destructive actions, no color / reduced-motion friendly, works on narrow terminals.
- Non-goals (initially): full web feature parity, daemon execution, mobile.

## Development

```bash
go test ./...
go run ./cmd/multicatui --help
go run ./cmd/multicatui version
```

## Status

Skeleton. The first milestones are defined by the Multica TUI project issues (Manager → Designer → Developer → CI → Reviewer → Tester).
