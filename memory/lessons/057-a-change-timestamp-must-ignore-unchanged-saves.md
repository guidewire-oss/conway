# A "last changed" time must ignore saves that change nothing

Plan history keeps the previous state before the first input change of a later
day. The first draft compared the day of `plans.updated_at` with the day of the
new save. That column also moves on a site-table edit and on a save that writes
identical inputs, so such a save early in the day made the next real change
look like the second of that day and no checkpoint was written.

Keep a separate time that moves only when the tracked columns differ
(`plans.inputs_changed_at`, set inside the trigger), and date the preserved
state with it. A general `updated_at` answers "was this row touched", not "did
the thing I am versioning change".

A new tracking column also needs a value on every INSERT path, not only a
backfill. In the draft before review, a scenario copy inserted a populated row
that took the column default of 0, so its first edit looked a day later than
the epoch and would have produced a checkpoint dated 1970. That never shipped:
the trigger now sets the column on insert and falls back to `updated_at` when
it reads 0, so a 1970 checkpoint today would point somewhere else. An
independent review found the gap; the specs written from the author's own
picture of the write paths did not.

A trigger was chosen over a Go helper because seven statements in three files
update plan inputs; the trigger also detects unchanged saves for free with
`IS DISTINCT FROM`.

Provenance: observed 2026-11-18 while writing the integration spec "ignores
unchanged saves and site edits without losing the earlier state" in
`server/planhistory_integration_test.go`; the rule is recorded in
`specs/034-living-plan-history.md:340` and implemented in
`server/db/migrations/0031_plan_checkpoints.sql`.
