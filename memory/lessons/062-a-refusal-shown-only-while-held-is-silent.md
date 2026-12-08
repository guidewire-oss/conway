# 062: A refusal shown only while the pointer is down is a silent refusal

A drag that could not be saved explained itself in the preview line, which
was cleared on release. The person saw the bar snap back and no reason. The
case that exposed it: an estimate of one week draws two weeks wide once
capacity loss is applied (1 / 0.9 rounds up to 2), so the bar looked
shrinkable while the drag's floor of one estimate week refused every attempt.

What to do: a refused gesture keeps its reason on screen after release, and
a floor is expressed in what the person sees (drawn weeks), not in the stored
unit (effort weeks).

Provenance: observed 2026-12-08 on a locally deployed build by scripting the
drag: the bar carried `data-estimate="1"` at 93px (two weeks), the held note
read "cannot resize below one estimate week", the note after release was
empty. Recorded as specs/036-direct-plan-editing.md Decision 9.
