# 063: Wire a delegated listener once per overlay, not once per opening

A panel that is rebuilt each time it opens replaced its contents and then
added a click listener to the overlay that outlives them. The second opening
left two listeners. The Revoke button asks for a confirming second press, so
both listeners ran on one click: the first armed it and the second revoked.

What to do: listeners on a node that survives a rebuild are added where the
node is created. Listeners on rebuilt contents may be added per rebuild. A
journey that closes and reopens a panel before using it finds this; a single
opening does not.

Provenance: observed 2026-12-09 by running tests/browser/api-tokens.mjs
against app/js/apitokens.js: after reopening the panel, one press of Revoke
returned 401 for the token where 200 was expected ("one press revokes
nothing").
