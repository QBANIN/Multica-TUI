Implements matrix row #88 (PRIV-211): Settings → Code (upstream `code-tab.tsx`, verified against `multica-ai/multica` @ `5090dcb`).

## What

New **Code** screen (Tab navigation, keyboard-first, one cursorable settings list):

- **GitHub**: installation list, connect (GET `.../github/connect`), disconnect (confirm), master switch + PR-sidebar / auto-link / co-authored-by toggles persisted via `PATCH /api/workspaces/{id}` settings merge (upstream `deriveGitHubSettings` defaults).
- **Repositories**: workspace `repos` list, add/remove via `updateWorkspace`, browse GitHub installation repositories with picker (Ctrl+S saves `clone_url`s).
- **Git identity**: agent git identity mode bot/host toggle, PR-merge status cycle (none/done, upstream `derivePRMergeStatus`).
- **VCS**: Forgejo/Gitea/GitLab connections — list, connect form (provider cycle with `S`, instance URL, access token), delete (confirm), rotate webhook (one-time secret shown in notice).
- **Plugins**: read-only installed-plugin list (`GET .../plugins`, 404 → empty, upstream behaviour).

## ASCII mockup

```
multicatui — Code · host: … · status: online
> GitHub integration            (on)
  GitHub: acme                  (Organization)
  Disconnect acme
  PR sidebar                    (on)
  Auto-link PRs to issues       (on)
  Co-authored-by trailer        (on)
  Agent git identity            (host)
  On PR merge, issue status     (done)
  Add repository
  Browse GitHub repositories
  https://github.com/a/b        (docs)
  Remove https://github.com/a/b
  Connect VCS (Forgejo/Gitea/GitLab)
  gitea: https://g.example      (me)
  Rotate webhook https://g.example
  Disconnect https://g.example
  Demo 1.0                      (enabled)
↑/↓ move · Enter/Space toggle · g connect GitHub · n connect VCS · r refresh
```

## Tests

- `internal/api/code_test.go`: all Code/VCS/GitHub/plugin endpoints against a stub server.
- `internal/tui/code_test.go`: list render, toggles, git identity, VCS form, repo add, webhook rotate.
- `go test ./... -timeout 60s` and `go vet ./...` green. Smoke: tmux absent, skipped (`scripts/smoke.sh`).
- Note: baseline `cea704b` did not build on its own (PRIV-216 `squads.go` was uncommitted); included verbatim from `agent/tui-developer/priv-216`.

Agent: Multica TUI Lead · Requested by: Qba · Issue: PRIV-208
