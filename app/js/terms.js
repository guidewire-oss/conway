import GLOSSARY from './glossary.js';

// terms.js — Conway's one glossary (IA audit, Finding 3).
//
// Every domain term is defined ONCE here and every view renders the same
// definition through the same affordance. Before this, the scoreboard had
// 14 good inline help dots, hygiene/simulator had their own copies of the
// same helper, and the Order view — the densest jargon surface in the app —
// had zero (measured 2026-08-23).
//
// Accessibility (WCAG 2.2 SC 1.3.1, failure F111): the affordance is a real
// <button> with an aria-label — not a bare span whose meaning is conveyed by
// presentation alone. Keyboard focusable; the tooltip shows on focus as well
// as hover.
//
// Writing rule (NN/g heuristic #2, match the real world): the SHORT label is
// what a planning manager says; the tooltip's first sentence must make sense
// to someone who has never read The Goal. The theory credit comes after.

// The definitions live in glossary.js, a module whose whole body is one JSON
// object, so the server can read the same file and serve it to assistants
// (specs/040-assistant-knowledge.md Decision 2). Keys are stable ids: views
// call term('rho') etc.
export const TERMS = GLOSSARY.terms;

// term(id) renders the affordance for a glossary entry: the visible label is
// optional (use it beside a bare column header; omit when the term itself is
// already on screen — then only the ? button appears).
// specs/011-bootstrap-adoption-debt.md:83: every help affordance remains keyboard reachable.
export function helpButton(text, label, { glossary = false } = {}) {
  if (!text) return '';
  const name = glossary ? `What does ${label} mean?` : `Explain ${label}`;
  return `<button type="button" class="btn btn-secondary btn-sm p-0 rounded-circle d-inline-flex align-items-center justify-content-center ms-1 help${glossary ? ' term-tip' : ''} lh-1" data-bs-toggle="tooltip" data-bs-title="${esc(text)}" title="${esc(text)}" aria-label="${esc(name)}">?</button>`;
}

export function term(id, label) {
  // Own-property only: an inherited key like 'toString' would otherwise render
  // a broken affordance from a non-entry.
  if (!Object.prototype.hasOwnProperty.call(TERMS, id)) return '';
  const t = TERMS[id];
  return `${label ? esc(label) : ''}${helpButton(t.tip, t.label, { glossary: true })}`;
}

// esc matches order.js's — duplicated here on purpose so terms.js has no
// import cycle with the view modules that import it.
const esc = (s) => String(s ?? '').replace(/[&<>"]/g, (c) =>
  ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
