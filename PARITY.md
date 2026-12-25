# Parzystość GUI → TUI (faza 12)

Źródło prawdy: trasy `~/multica/apps/web/app/[workspaceSlug]/(dashboard)/*`.
Data: 2026-12-25. ✅ = ekran/subkomenda, ⚠️ = częściowo, ❌ = świadomie pominięte.

| GUI | TUI | Uwagi |
|---|---|---|
| issues, issues/[id] | ✅ Issues + Issue detail | filtry, komentarze, załączniki |
| my-issues | ✅ My issues | |
| inbox | ✅ Inbox | |
| chat | ✅ Chat | sesje + wysyłanie |
| agents, agents/new | ✅ Agents + create/edit/delete | `CreateAgentFull` (description/model) |
| squads | ✅ Squads + create/edit/delete | |
| autopilots | ✅ Autopilots + create/edit/delete | |
| projects, projects/[id] | ✅ Projects + detail + create/edit/delete | `GetProject` (issue/done counts) |
| runtimes, runtimes/[id] | ✅ Runtimes + detail + rename/delete | upstream ma tylko `PATCH /{id}` — brak `GET /{id}` |
| members | ✅ Members | read-only (upstream: bez zapisu z UI) |
| skills | ✅ Skills | read-only |
| usage | ✅ Usage | `GetUsageDaily(30)` |
| billing | ✅ Billing (balance, read-only) | kształt best-effort (proxy `cloud-billing`); top-up w web |
| settings | ✅ Config (`,`) | token/server/workspace/theme; zapis pliku tylko |
| search | ✅ `multicatui search <q>` | `GET /api/issues/search?q=` |
| runs | ✅ Runs + detail | |
| plan (New plan) | ✅ New plan | |
| issues — subkomendy CLI | ✅ `project create`, `runtime rename` | `search` jak wyżej |

Świadomie pominięte (❌): edycja zasobów projektu (resources), import
lokalnych skilli, `unbind-agents-and-delete` runtimes, checkout/portal
Stripe, widoki mobilne (GUI) — TUI ma klawiaturę-only, NO_COLOR/TERM=dumb
i rozmiary 40×20…120×35 (goldeny).

## Dostępność (faza 12)
- Klawiatura-only: `↑/↓ j/k`, `Enter`, `e/d/c`, `?` help, `q` quit — bez myszy.
- NO_COLOR / TERM=dumb: mono palette, ramki Unicode zostają (goldeny `*-dumb`).
- `MULTICA_TUI_ANIMATIONS=0`: reduced motion.
- Wąskie terminale: goldeny 40×20 dla wszystkich ekranów listowych.

## Release (faza 13)
- `goreleaser` (`.goreleaser.yaml`): binarny static + `.deb` (nfpm), changelog z git.
- `scripts/package.sh` (lokalny pakiet), `scripts/smoke.sh` (jeden pty, `timeout 10s`).
- Exit: `go test ./... -timeout 60s` ✅, `go vet ./...` ✅, smoke ✅ (wynik w komentarzu PR).
