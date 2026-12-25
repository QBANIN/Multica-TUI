# Plan: Multica-TUI — GUI multica.ai → TUI

Stan: 2026-12-25, `HEAD` = a904078 (fazy 0–7 z poprzedniego PLAN.md zrobione).
Weryfikacja: `go test ./... -timeout 60s` ✅, `go vet ./...` ✅ (3 FAIL z PLAN.md już nie ma).

## 1. Analiza kodu

| Warstwa | Stan |
|---|---|
| `cmd/multicatui` | Cobra, 132 LOC. Root = TUI, `version`, `completion`. Brak subkomend operacyjnych. |
| `internal/config` | Flagi > env > `.multica/config.json` (token `mul_…`, `MULTICA_SERVER_URL`, workspace). |
| `internal/api` (18 plików, 2554 LOC) | Klient REST + WS (`gorilla/websocket`). Czytanie: issues, comments, activity, agents, squads, runs, chat, projects, runtimes, autopilots, my-issues, inbox, members, skills, usage. Zapis: issues, comments, agents, squads, autopilots, chat. |
| `internal/tui` (64 pliki, 18974 LOC) | Bubble Tea **v2.4.1** + bubbles v2 + loom/tml/swatch/shot (loom przez `replace => ./third_party/loom`). 13 ekranów w `screens.go` (issues+detail, my-issues, inbox, chat, agents, squads, runs, projects, runtimes, autopilots, plan, config/login), realtime WS → invalidate, theme watch, 43 golden files. |

**Rozjazdy dokumentacji (do naprawy w fazie 8):** `README.md`/`AGENTS.md` twierdzą
Bubble Tea v1.3.11 — faktycznie v2. `PLAN.md` (poprzedni) twierdził, że fazy 0–7
nie istnieją. `go.mod`: Go 1.26.0, nie 1.25.

### Luki parzystości (GUI: `~/multica/apps/web/app/[workspaceSlug]/(dashboard)`)

| GUI | TUI | API |
|---|---|---|
| members, members/[id] | ❌ brak ekranu | ✅ `ListMembers` (tylko test) |
| skills, skills/[id] | ❌ brak ekranu | ✅ `ListSkills` (tylko test) |
| usage | ❌ brak ekranu | ✅ `GetUsageDaily` (tylko test) |
| billing | ❌ brak | ❌ brak |
| settings | ❌ brak | ❌ brak (config = tylko login/token) |
| projects/[id], runtimes/[id] | lista read-only | ❌ brak detail/write |
| agents/new, edycja pól | tylko nazwa/runtime | ⚠️ `CreateAgent` minimalny |
| search server-side, filtry | tylko lokalny filtr | ❌ brak parametrów query |

## 2. Skille (zainstalowane: `.agents/skills/`, 59, `skills-lock.json`)

Instalacja: `npx -y skills add <repo> -p -y -a pi -s <skill>`. W tej sesji
dodano 8 brakujących; reszta była już na dysku:

- **Go (wszystkie 46 z `samber/cc-skills-golang`)**: testing, concurrency, context,
  error-handling, safety, security, lint, cobra, viper, dependency-management,
  design-patterns, structs-interfaces, refactoring, modernize, performance,
  benchmark, observability, documentation, pkg-go-dev, popular-libraries,
  project-layout, code-style, naming, continuous-integration, stay-updated.
- **TUI/Charm**: `bubbletea` (pedronauck), `tui-design`, `systematic-debugging`,
  `verification-before-completion` (pedronauck) — **nowe**; `charmbracelet-lipgloss`,
  `charmbracelet-bubbles`, `charmbracelet-migration`, `charmbracelet-testing`
  (newbpydev) — **nowe**; `terminal-ui` (pproenca, Ink/Clack — tylko orientacyjnie).
- **Release**: `go-publishing` (illescasDaniel, GoReleaser) — **nowe**.
- **Domena**: `multica-platform` (symlink do `~/multica/server/.../builtin_skills`),
  `websocket-engineer` (Jeffallan), `reverse-api-engineer` (kalil0321).
- Brak dedykowanego skilla tuios/loom — źródłem prawdy jest `third_party/loom/`.

## 3. Fazy

### Faza 8 — Zamrożenie stanu ✅ (doki BT v2/Go 1.26; goldeny odświeżone świadomie; smoke pty — tylko na końcu PR)
1. Popraw `README.md`/`AGENTS.md`: BT v2.4.1, `replace` loom, Go 1.26.
2. Zamroź goldeny: `go test ./internal/tui/ -run TestConfigGolden -update` tylko
   świadomie; `git diff` goldens jako regresja.
3. Exit: `go test ./... -timeout 60s` + `go vet ./...` zielone, jeden smoke
   `timeout 10s scripts/smoke.sh` (wynik w komentarzu PR).

### Faza 9 — Brakujące ekrany read-only ✅ (Members/Skills/Usage: `wsEnterScreen`→`wsLoadedMsg`→`wsListLines`/`loomWSBody`, `members_skills_usage_test.go`, `go test ./...` ✅)
Members, Skills, Usage — API gotowe, wystarczy ekran `loomRowsBody` + golden
(40×20, 80×24, 120×35, nocolor/dumb). `golang-testing` + `charmbracelet-testing`.
Exit: 3 ekrany w `screens.go`, testy Update/View zielone.

### Faza 10 — Detale i zapis ✅ (Projects/Runtimes detail+write, CreateAgentFull, CLI subkomendy)
Projects/[id] i Runtimes/[id] (detail + write), pełny formularz agenta
(`CreateAgent`/`UpdateAgent` o pola z handlera serwera), subkomendy Cobra
(`multicatui issue create …`) dla skryptów. `reverse-api-engineer` na
`~/multica/server/internal/handler` przed każdą nową metodą API.
Exit: każda mutacja ma potwierdzenie destrukcyjne; pokrycie API testami.

### Faza 11 — Settings, Billing, search ✅ (Config=Settings, Billing balance, SearchIssues+CLI search)
Settings (edycja `config.json`, theme, timeout), Billing (tylko odczyt —
sprawdź czy istnieje endpoint; jeśli nie — `TODO` + skip), wyszukiwanie
server-side (parametr `q` w `listIssues` itd.). `golang-concurrency` dla
debounce'u wyszukiwania.

### Faza 12 — Parzystość i polerowanie ✅ (PARITY.md, dostępność w goldonach)
Checklist GUI vs TUI (każda trasa z §1 → ekran / „świadomie pominięte"),
dostępność: klawiatura-only, NO_COLOR, wąskie terminale (40×20), reduced motion.
`pixelcraft-tui`, `tui-design`, `verification-before-completion`.

### Faza 13 — Release ✅ (.goreleaser.yaml + .deb, smoke: tmux brak → skip)
`go-publishing`: tag → GoReleaser (`.deb` + binarny static, już w
`.goreleaser.yaml`), `scripts/package.sh`, release notes z checklistą parzystości.
Exit: `scripts/smoke.sh` ✅ na czystej instalacji, `go test ./...` ✅.

## Reguła weryfikacji (AGENTS.md)
Szybkie testy jednostkowe/render + goldeny; `pty`/`tmux` tylko raz, na końcu PR.
