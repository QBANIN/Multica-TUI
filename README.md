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

## Download (Linux amd64)

Prebuilt binaries are published on the
[GitHub Releases](https://github.com/QBANIN/Multica-TUI/releases) page.
Debian/Ubuntu:

```bash
sudo dpkg -i multicatui_0.1.0_amd64.deb   # or: sudo apt install ./multicatui_0.1.0_amd64.deb
multicatui version
```

Or download the bare static binary (`multicatui-linux-amd64`) and run it
directly. To build both from source:

```bash
scripts/package.sh v0.1.0   # writes dist/multicatui-linux-amd64 and dist/*.deb
```

## Running from the console

### Prerequisites

- **Go 1.26 or newer** (see `go.mod`) — only to build/run from source.
- A reachable **Multica server**: the default is the cloud
  `https://api.multica.ai`; for a self-hosted server set the URL (see below).
- The **`multica` CLI** — only to sign in and obtain an API token
  (`mul_…`). `multicatui` talks to the server API directly and does not
  invoke `multica` at runtime.
- A real terminal: with no arguments, `multicatui` starts the TUI only when
  stdout is a TTY; piped output prints `--help` instead.

### 1. Sign in / get a token

```bash
multica login            # browser sign-in; stores ~/.multica/config.json
# or: multica login --token mul_…   # personal access token
```

`multicatui` reuses that file automatically (same `server_url` / `token` /
`workspace_id` keys). Alternatively export the values yourself:

```bash
export MULTICA_TOKEN='mul_…'          # required, no default
export MULTICA_SERVER_URL='http://localhost:8080'  # self-hosted only
export MULTICA_WORKSPACE_ID='…'       # optional
```

### 2. Build and run

```bash
make build   # release binary (~16 MiB, CGO_ENABLED=0, -trimpath, -s -w)
./multicatui                       # TUI (needs a TTY)
./multicatui --help                # all flags/subcommands
./multicatui version               # print build info
# No build needed for a quick try:
go run ./cmd/multicatui
```

### Configuration

Precedence: command-line flags > environment > `.multica/config.json`
(walked up from the current directory, then `$HOME/.multica/config.json`)
> built-in defaults. The server URL defaults to `https://api.multica.ai`;
there is no default token — startup fails with
`Error: token is not set (use --token, MULTICA_TOKEN, or .multica/config.json)`
until one is provided.

| Flag | Environment | Meaning |
|---|---|---|
| `--server-url` | `MULTICA_SERVER_URL` | Multica server API base URL (must be `http(s)://…`) |
| `--token` | `MULTICA_TOKEN` | API token (`mul_…`) |
| `--workspace` | `MULTICA_WORKSPACE_ID` | Workspace ID (optional) |
| `--color` | — | Force colour, overriding `NO_COLOR`/`TERM=dumb` (frames stay Unicode) |
| `--no-color` | — | Force mono (no colour), overriding `COLORTERM`/`TERM` |

Other environment variables: `MULTICA_HTTP_TIMEOUT` (per-request timeout,
e.g. `30s` or bare seconds; default `30s`); `NO_COLOR` or `TERM=dumb`
disables color. Subcommands: `version`, `help`, Cobra's generated `completion`, and the
non-interactive CRUD commands `issues` (list/get/create/update),
`projects` (list/get/create), `agents` (list/get) and `docs` (list/get) —
each with `--output text|json`; an API error exits non-zero without
starting the TUI.

### 3. Development

```bash
make build
make vet
make test
```

## Status

Implemented: issues, issue detail, agents, squads, runs, chat, projects,
my issues, inbox, runtimes and autopilots (read-only where noted in the
code). Further milestones are defined by the project issues.

## Rendering

Boxed screens are drawn only by tuios `loom` (`Surface.Render`, `<modal>`
frames, role palettes). `NO_COLOR`/`TERM=dumb` drop colour only, frames
stay Unicode `╭─╮`; the host never picks `loom.ASCII` or draws `+-`
borders. Bubble Tea owns only Model/Update/keys. Tests are fast unit/render tests (`go test ./...`,
`-timeout 60s`); a pty/tmux smoke run is final-only.

## tuios (PRIV-134 addendum)

Checked against tuios.dev / github.com/Gaurav-Gosain/tuios:
Bubble Tea is **v2** (`charm.land/bubbletea/v2` v2.4.1, migrated in
phase 1; `KeyPressMsg`, `WindowSizeMsg`, mouse, Program API).
`tuios.dev/shot` **is** adopted, test-only (`shot_test.go`:
cell buffer → `shot.RenderText`). `vt` (ghostty backend, Go 1.26) and
`swatch` (color science; palette already ANSI-256 in `styles.go`) and
`pkg/tuios` (window manager) are not taken. `loom` is vendored via
`replace => ./third_party/loom` in `go.mod`.

## tuios-style UI (PRIV-137)

List screens (Issues, Agents, Squads, Runs, Chat sessions) render
through `tuios.dev/loom` v0.2.2 + `tuios.dev/tml` v0.1.1 (exact
versions in `go.mod`, never `@latest` (vendored via `replace => ./third_party/loom`)); Config/Plan/Preview
keep the tcell cell-buffer. Palette: `tuios.dev/swatch` v0.1.1 static
only, `loom.DefaultPalette` fallback. Depth from env: `NO_COLOR`/
`TERM=dumb` -> ASCII, `COLORTERM=truecolor|24bit` -> TrueColor,
`*256color*` -> Color256, else Color16. `MULTICA_TUI_ANIMATIONS=0`
forces reduced motion. Mouse: `tea.WithMouseAllMotion`, one
`convertMouse` mapping; wheel is +-3 rows. Pinned: `loom v0.2.2`,
`tml v0.1.1`, `swatch v0.1.1`, `shot v0.2.1` (test-only), Bubble Tea
v2.4.1. Tests: `go test -race -timeout 60s ./...` + `go vet ./...`;
`scripts/smoke.sh` is the one final pty smoke.
