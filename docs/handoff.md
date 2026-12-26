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
- Assignee does not change → **no `assign` at all**. One mention link,
  or nothing if a run is already active.

Never `assign` away and back. If the assignee is already the next agent,
assigning "precz i z powrotem" cancels the run that may already be going
and starts a duplicate. Do nothing instead.

## Order (mandatory)

1. Idempotency first: `issue get` + last comment + `issue runs --active`.
   If the deliverable for the current head/trigger already exists and the
   next agent has an active run, stop — no comment, no assign.
2. Post the result comment (`--content-file`, `--parent <trigger-id>`,
   two sections: **Dla człowieka** / **Dla agentów**). No mention link
   if step 3 will assign.
3. `issue status <id> <status>` — status never cancels a run.
4. `assign` once, only if the assignee actually changes.
5. Verify: `issue get --compact` shows the expected `assignee_id` and
   `status`, and `issue runs --active` is non-empty. If not, repeat
   step 4 once — never more.

## Lead / wakeup / autopilot are read-only backups

- Promote a stage only when there is **no** active run **and** no result
  comment for the current state. The finisher promotes first; the Lead
  promotes only if the finisher did not.
- Wakeup (30 min) and autopilot (1 h) must never `assign` or post a
  result comment. They only check: no active run + no handoff comment →
  one `assign` to the stage owner. Otherwise do nothing.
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

`done` is written by the finisher only after the handoff above is
verified; a stage is promoted by the finisher in the same run, Lead as
backup only.
