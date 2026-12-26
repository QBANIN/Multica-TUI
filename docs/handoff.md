# Handoff: one dispatch, never two

Why runs show **"Cancelled by Multica TUI Lead"**: `multica issue assign`
cancels every existing task/run on the issue. The old instructions told
agents to `assign` away and back, to combine `assign` + a `mention://agent/…`
link, and let both the finisher and the Lead (wakeup every 30 min,
autopilot every 1 h) promote a stage. Each extra `assign` killed the run
started by the previous one; the label names whoever assigned last — usually
the Lead. The agents were not at fault.

The squad/workspace brief is generated, not versioned here, so this file is
the durable rule. If it conflicts with a generated brief, this file wins
until the brief is regenerated from it.

## The one rule

Per handoff, use **exactly one** dispatch mechanism:

- Assignee changes → one `assign`, and it is the **last** action.
  No `mention://agent/…` link anywhere in the result comment.
- Assignee does not change → **no `assign` at all**. If a run is
  already active, do nothing. If no run is active, one mention link
  (that is the one dispatch — "do nothing" with no run wakes nobody).

Never `assign` away and back: if the assignee is already the next
agent, assigning "precz i z powrotem" cancels the run that may already
be going and starts a duplicate.

## Order (mandatory)

1. Idempotency first: `issue get` + last comment + `issue runs --active`.
   If the deliverable for the current head/trigger already exists and the
   next agent has an active run, stop — no comment, no assign.
2. Post the result comment (`--content-file`, `--parent <trigger-id>`,
   two sections: **Dla człowieka** / **Dla agentów**). No mention link
   if step 3 will assign.
3. `issue status <id> <status>` — assumed not to cancel a run
   (brief claim, not verified against the server; never rely on it
   alone — step 5 is the check).
4. `assign` once, only if the assignee actually changes.
5. Verify: `issue get --compact` shows the expected `assignee_id` and
   `status`, and `issue runs --active` is non-empty. Repeat step 4
   **only if `issue runs --active` is empty** (and the assignee is
   wrong) — never re-`assign` while a run is active, and never
   re-`assign` just because the assignee is already correct but the
   run is still starting.

## Lead / wakeup / autopilot are read-only backups

- Backup fires on **one condition only: `issue runs --active` is
  empty** after the finisher's verification window. Not "no result
  comment": a crash between steps 2 and 4 leaves a comment and no
  run, and a comment-based check would never fire. The finisher
  promotes first; the Lead promotes only if that check still fails.
- Wakeup (30 min) and autopilot (1 h) must never post a result
  comment and never dispatch while a run is active. If
  `issue runs --active` is empty, they make exactly one dispatch:
  `assign` only if the assignee differs from the stage owner,
  otherwise one mention. Otherwise do nothing.
- Never re-assign the current assignee to "make sure". That cancels
  their run and is the exact bug this file fixes.

## Handoff table

| Result | Next agent | Status |
|---|---|---|
| Developer: PR + green CI | TUI Code Reviewer | `in_review` |
| Developer: fixes after review / FAIL | TUI Code Reviewer | `in_review` |
| Reviewer: zero blocker/major | TUI Tester | `in_review` |
| Reviewer: blocker/major | TUI Developer | `in_progress` |
| Tester: PASS | Multica TUI Lead (merge) | `in_review` |
| Tester: FAIL | TUI Developer | `in_progress` |
| Lead: PASS + merge | — | `done` |
| Lead: next milestone | Designer or Developer | `todo` |

`done` is written by the Lead only, after PASS + merge (the
`Lead: PASS + merge` row) — never by a finisher at handoff: finishers write the status in
the table (`in_review` / `in_progress` / `todo`). Exception: spec
acceptance always gets a comment in the Designer's thread **and**
`done`, even if the spec already existed.
