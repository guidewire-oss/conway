# A capacity reservation must start where its work is ready, and a changed handler signature can silence its own tests

Reserving a hand-placed slice's weeks before the schedule walk lets it keep
its week against higher-priority work. Reserving at the pinned week alone is
wrong when the slice depends on work that is not finished by then: the
reservation takes weeks the predecessor needs, the predecessor moves later,
and the slice it was meant to help moves with it. Find readiness from a run
without reservations and start each reservation at the later of the pin and
that week. See specs/036-direct-plan-editing.md:207 and
server/planning/pinholds.go:78.

The plan handler specs pass handlers through a type switch on their function
type. Adding a parameter to `editPlanInitiatives` compiled, matched no case,
and four refusal specs then failed on a recorder that was never written,
reporting 200. Keep a handler's signature and add a second entry point when a
variant is needed. See server/planhandlers_test.go:467.

Provenance: observed 2026-12-08 via `go test ./server/planning/` (the spec
"never lets a pin beat a dependency's readiness" reported start week 7, not 3)
and `go test ./server/` (four `PATCH /api/plan/{id}/initiatives` specs
reported 200) while building spec 036 increment 1.
