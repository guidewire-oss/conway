# 061: A gesture nobody can see is not shipped

Timeline drag editing passed its unit tests and its browser journey and still
failed the first person who tried it. Two causes, both invisible to the tests:

- The journey switched to the By team view before dragging. The default view,
  By initiative, drew bars with no edit data, so a drag there did nothing and
  said nothing.
- Nothing on a bar showed that its edges were handles. The only affordance
  was a cursor set after the pointer was already down.

What to do: a browser journey for an interaction starts from the view a
person lands on, and asserts the affordance (here the computed style of the
edge grips) before it asserts the result of the gesture.

Provenance: observed 2026-12-08 by driving a locally deployed build with a
scripted browser: the By initiative view reported 0 bars with
`data-initiative`, the By team view dragged normally. Fixed alongside
specs/036-direct-plan-editing.md Decision 6; the journey is
tests/browser/timeline-push.mjs.
