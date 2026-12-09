# 064: A stand-in server agrees with whatever you assumed

The tool server's specs ran against a fake Conway that answered any request
it was given, and all passed. The first run against a real server found that
one of ten tools could not work: the weekly-review question is refused unless
the request names a snapshot or says `"snapshotId":"manual"`, and again unless
it carries a review date. The fake had no way to know either rule, so the
specs proved only that the client sent what its author expected.

What to do: a client of an HTTP API gets one end-to-end run against the real
server before it is called done, covering every route it uses once. The
stand-in specs stay, for failures a real server will not produce on demand
(timeouts, oversized answers, redirects). Then pin what the real run taught
in a stand-in spec, so the request shape cannot drift back.

Provenance: observed 2026-12-09 by driving `mcpserver` over stdio against a
locally started server: `ask_plan` with task `review` returned HTTP 400
"Choose a snapshot or explicitly choose Manual review.", then "review date
must be YYYY-MM-DD". The snapshot rule is in server/assistant.go, in the
`review` case of the assistant handler; the date rule is reached from there
through `prepareWeeklyReview` in server/weeklyreviews.go, which calls
`planning.ValidateReviewDateZone`.
