# 067: A read made when a plan opens breaks every journey that stubs the plan

Plan comments added one request to opening a plan: the page reads
`/api/plan/{id}/comments` to show the open count. The Bootstrap adoption
journey opens a plan that exists only as stubbed routes, had no stub for the
new read, and fails on any console error. The server answered 404, the browser
logged it, and a journey about themes and drafts failed on a feature it never
touches. The comments journey and every page test passed, so the failure only
showed in the full browser suite.

Two more things from the same pass:

- A wait on a status line proves nothing when the line already holds the same
  words. Resolving two comments in a row both end with "Comment resolved", so
  the second wait returned before the second request. Wait on what the action
  changes (the number of rows in the resolved group), not on its message.
- A dialog that repaints by replacing its whole content loses whatever the
  person had typed or opened. Read the typed text, the chosen option and the
  open state out of the page before each repaint, and keep live regions outside
  the part that is replaced so a message written after a repaint is announced.

What to do: when a feature adds a request to opening a plan, grep the browser
journeys for `page.route('**/api/plan/` and add the stub to each journey that
builds a plan from stubs. Run the full browser suite, not only the feature's
own journey, before calling the feature done.

Provenance: observed 2026-12-10 via the full database and browser run on
`feat/plan-comments` (`tests/browser/bootstrap-adoption.mjs:471` failed with
three "404 (Not Found) .../api/plan/atlas-plan/comments" console errors; the
journey passed once the stub was added), and via
`tests/browser/plan-comments.mjs` failing on "the group opens to show what was
just resolved" until the wait was changed. The repaint findings came from the
independent review of the branch on the same day; the page code is
`app/js/plancomments.js` (`openComments`, `keep`, `paint`).
