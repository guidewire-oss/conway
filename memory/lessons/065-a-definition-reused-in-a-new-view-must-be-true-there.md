# 065: A definition reused in a new view must be true there

The glossary's entry for load said "work in progress divided by what it can
handle at once". That was written for the week-by-week view. When the
Dependencies legend and the assistant's `define_term` started showing the same
entry, it described the wrong calculation: in that view load is weeks of work
asked divided by weeks available in the period. The specs passed, because they
checked that the page and the tool show the same text, not that the text is
right for the place it appears.

What to do: when an existing glossary entry is given a new place to appear,
read the entry in that place. Either word the definition so it is true
everywhere it is shown and put the per-view calculation in `derived`, or give
the new view its own entry. One source of words removes disagreement between
the page and the assistant; it does not make the words correct.

Related: a refusal from Conway reaches the assistant only if it is short. The
tool server does not repeat a reason over 500 bytes (`mcpserver/conway.go`,
`refusal` and `knowledgeNotFound`), so a route that lists every guide section
in its 404 would have had that list discarded and replaced by a generic
not-found message. Offer the closest few names, not the whole list.

Provenance: observed 2026-12-09 via an end-to-end run of `conway-mcp` over
stdio against a local Conway built from `feat/assistant-knowledge`:
`define_term {"term":"rho"}` returned the work-in-progress wording for the
Dependencies view. Entry: `app/js/glossary.js`, `rho`. The 500-byte limit:
`mcpserver/conway.go`, `func (c *conway) refusal`.
