# multicatui

A keyboard-first terminal client for [Multica](https://github.com/multica-ai/multica) —
the team workspace for coding agents.

`multicatui` is a separate terminal client for the same Multica server
(cloud or self-hosted). It talks to the server through its API, so it is
not a fork of the web UI and has no backend or database of its own.
It is for people who work in the terminal and want issues, agents,
squads, projects, chat and runs without a browser.

## Features

The interactive TUI provides:

- **Issues** — list, detail, My issues, create and update, with comments.
- **Agents, squads and runs** — browse agents and inspect agent runs;
  squads support create, update, delete and member management.
- **Projects and workspaces** — list, detail and create projects, manage
  workspaces and members.
- **Chat** — conversations with agents and the team.
- **Inbox and Home** — notifications and a workspace overview.
- **Docs, skills, runtimes and autopilots** — browse and manage workspace
  docs, agent skills, runtimes and autopilots.
- **Usage, code and apps** — read-only views of usage statistics, code
  and connected apps.
- **Config, settings and auth** — set the server, token, workspace and
  theme, and manage sign-in from the TUI.

Non-interactive subcommands (no TUI started) cover:

- `issues list|get|create|update`, `projects list|get|create`,
  `agents list|get` and `docs list|get`, accepting `--output text|json`.
- `auth logout|callback|refresh|cli-token|cli-code`, `auth mcp authorize`,
  `auth billing-checkout`, `auth onboard` and `auth bind`, plus
  `version` and Cobra's generated `completion`.

## Installation

Prebuilt binaries are published on the
[GitHub Releases](https://github.com/QBANIN/Multica-TUI/releases) page
(linux/darwin/windows, amd64/arm64). In file names, `<version>` is the
release tag without the leading `v` (for example `0.2.0` for tag
`v0.2.0`); see the [latest release](https://github.com/QBANIN/Multica-TUI/releases/latest).

### Debian / Ubuntu

```bash
sudo dpkg -i multicatui_<version>_amd64.deb
multicatui version
```

### Bare binary

Download the archive for your OS and architecture, for example
`multicatui_<version>_linux_amd64.tar.gz`, extract it, and run
`multicatui` directly. The binary is statically linked and needs no
runtime dependencies.

### From source

Requires Go 1.26 or newer (see `go.mod`):

```bash
git clone https://github.com/QBANIN/Multica-TUI.git
cd Multica-TUI
make build          # produces ./multicatui
./multicatui        # TUI; needs a TTY
```

## Running

### Prerequisites

- A reachable Multica server. The default is the cloud server,
  `https://api.multica.ai`; for a self-hosted server set the URL (see
  [Configuration](#configuration)).
- The `multica` CLI, only to sign in and obtain an API token (`mul_…`).
  `multicatui` talks to the server API directly and does not invoke
  `multica` at runtime.
- A real terminal: with no arguments, `multicatui` starts the TUI only
  when stdout is a TTY; piped output prints `--help` instead.

### Sign in / get a token

```bash
multica login            # browser sign-in; stores ~/.multica/config.json
# or: multica login --token mul_…   # personal access token
```

`multicatui` reuses that file automatically. Alternatively export the
values yourself:

```bash
export MULTICA_TOKEN='mul_…'          # required, no default
export MULTICA_SERVER_URL='http://localhost:8080'  # self-hosted only
export MULTICA_WORKSPACE_ID='…'       # optional
```

### Build and run

```bash
./multicatui                       # TUI (needs a TTY) — build first, see above
./multicatui --help                # all flags and subcommands
./multicatui version               # print build info
# No build needed for a quick try:
go run ./cmd/multicatui
```

Without a token, the TUI opens its Config screen so you can enter one;
non-interactive subcommands fail until a token is provided.

## Configuration

Precedence: command-line flags > environment > `.multica/config.json`
(walked up from the current directory, then `$HOME/.multica/config.json`)
> built-in defaults. The server URL defaults to
`https://api.multica.ai`; there is no default token.

| Flag | Environment | Meaning |
|---|---|---|
| `--server-url` | `MULTICA_SERVER_URL` | Multica server API base URL (must be `http(s)://…`) |
| `--token` | `MULTICA_TOKEN` | API token (`mul_…`) |
| `--workspace` | `MULTICA_WORKSPACE_ID` | Workspace ID (optional) |
| `--theme` | `MULTICATUI_THEME` | Colour theme name or `.json` path |
| `--color` | — | Force colour, overriding `NO_COLOR`/`TERM=dumb` (frames stay Unicode) |
| `--no-color` | — | Force mono (no colour), overriding `COLORTERM`/`TERM` |

Other environment variables: `MULTICA_HTTP_TIMEOUT` (per-request timeout,
a duration such as `30s` or bare seconds; default `30s`); `NO_COLOR` or
`TERM=dumb` disables colour.

## Build and development

```bash
make build        # static, trimmed build (CGO_ENABLED=0)
make vet          # go vet ./...
make test         # go test -timeout 180s ./...
make check-size   # fails if the binary exceeds 20 MiB
```

Packaging (Linux amd64 binary plus a `.deb`) derives the version from
the latest git tag when no version is given:

```bash
scripts/package.sh            # writes dist/multicatui-linux-amd64 and dist/*.deb
scripts/package.sh v0.2.0     # explicit version
```

CI (`.github/workflows/ci.yml`) runs `go build ./...`, `go vet ./...`
and `NO_COLOR=1 go test -race -timeout 60s ./...`. A single final
pty smoke run is available via `scripts/smoke.sh` (skips cleanly when
`tmux` is absent).

## Technical data

- **Module:** `github.com/QBANIN/multicatui`, Go 1.26 (`go.mod` is the
  source of truth for dependency versions).
- **Stack:** Bubble Tea v2, Bubbles v2 and Lipgloss v2 (Charm) for the TUI, Cobra for subcommands, plus `tuios.dev/loom`, `tuios.dev/shot`, `tuios.dev/swatch` and `tuios.dev/tml`.
- **Build:** static `CGO_ENABLED=0` build with `-trimpath`, `-s -w`
  and `-buildvcs=false`.
