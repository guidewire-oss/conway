# 066: Start-up navigation can eat the link a person arrived on

A person with no manager role opened a link to a plan shared with them, signed
in, and landed on the Flow Game. The page's start-up gates a non-staff account
by clicking the game tab, and a tab click writes its view into the address. By
the time the workspace was restored from the address, `view=plan` had become
`view=game`, so the plan the link named was never opened. The page tests
passed: they evaluate the restore function alone, with the address as it
arrived.

What to do: any click the page makes for itself during start-up goes through
`restoringRoute`, so the address stays what the person arrived on until the
restore has read it. When a feature adds a new kind of person who arrives by
link, drive that arrival in a real browser from sign-in, not only the restore
function.

Provenance: observed 2026-12-10 by running `tests/browser/plan-sharing.mjs`
through `server/planaccess_browser_test.go`; the guest's page reported
`?view=game&plan=<id>` and the game's notice. Cause in `applyRoleGating` in
`app/js/main.js`; the spec line it broke is `specs/042-plan-sharing.md:118`.
