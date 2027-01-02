---
name: github-gh-cli-multica
description: "Praca z GitHub przez gh CLI: issues, PR, CI/CD, releases; konwencje gałęzi i commitów, przepływ PR→CI→merge, bezpieczeństwo tokena. Token zapisany w konfiguracji gh (konto QBANIN)."
---

# GitHub (gh CLI)

Używaj `gh` CLI do wszystkich operacji na GitHub (repo, issues, PR, CI, releases). Token jest zapisany w konfiguracji gh konta QBANIN (`gh auth status` — zweryfikuj przed pierwszą operacją). Jeśli gh nie jest dostępne, użyj zmiennej środowiskowej `GITHUB_TOKEN` z `curl -H "Authorization: Bearer $GITHUB_TOKEN"`.

## Podstawy
- `gh auth status` — weryfikacja logowania.
- Issues: `gh issue list -R OWNER/REPO`, `gh issue view N --comments`, `gh issue create --title ... --body-file ...`, `gh issue edit N`, `gh issue comment N --body ...`.
- PR: `gh pr create --base main --head <branch> --title ... --body-file ...`, `gh pr view N --json ...`, `gh pr checks N`, `gh pr merge N --squash --delete-branch`, `gh pr diff N`.
- CI: `gh run list -R OWNER/REPO --limit 10`, `gh run view <id> --log-failed`, `gh workflow run <name> -f branch=main`.
- Releases: `gh release create v1.2.3 dist/app.apk --title ... --notes-file ...`, `gh release view --json assets`.
- Raw API gdy CLI nie wystarcza: `gh api repos/OWNER/REPO/actions/runs`.

## Konwencje projektu
- Gałąź funkcjonalna: `feat/krótki-opis`, `fix/...`, `chore/...`; commit-y w conventional commits (feat/fix/docs/refactor/test/chore + scope).
- Właściwy przepływ: feature branch → PR na `main` → CI zielone → squash merge + delete-branch.
- Never: commit sekretów, merge na main pomimo czerwonego CI, force-push na main, commit bezpośrednio na main (poza hotfixem zatwierdzonym przez Managera).
- Release APK: tag `vX.Y.Z`, GitHub Release z artefaktem APK, release notes wg skilla Release Notes.
- Po każdej zmianie w `.github/workflows` przejrzyj logi ostatniego runa (`gh run view --log-failed`), aby potwierdzić, że pipeline nie pęka.

## Bezpieczeństwo
- Token tylko przez stdin/gh config — nigdy w kodzie, logach, komentarzach PR ani nazwach.
- Nie udostępniaj tokenu w `gh api` headers w logach; nie wrzucaj go do repo (nawet w pliku .env).
