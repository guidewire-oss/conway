// The words around the Dependencies diagram and its load table. Every
// explanation comes from the glossary, so the page and an assistant asking
// Conway what a mark means read the same text.
import { term } from './terms.js';

export function networkLegendHTML(mode) {
  const showing = mode === 'after' ? 'with levers' : 'current inputs';
  return `<p class="hint">Node number and size${term('network-node')} · Ring colour${term('network-ring')} · showing <b>${showing}</b></p>`;
}

export function loadTableHeadHTML() {
  return '<thead><tr>'
    + '<th scope="col">Pod</th>'
    + `<th scope="col">ρ now${term('rho-now-after')}</th>`
    + '<th scope="col">ρ after</th>'
    + `<th scope="col">Weeks asked${term('demand-weeks')} / available${term('capacity-weeks')}</th>`
    + `<th scope="col">Tracks${term('tracks')}</th>`
    + '</tr></thead>';
}

export function loadColoursHTML() {
  return `<p class="hint">Load ρ${term('rho')} · Load colours${term('load-colours')}</p>`;
}

// doneWeeksNoteHTML says how much of a team's estimates was left out of its
// load because that work is already done on an initiative in flight. Empty
// when nothing was left out, so teams without in-flight work read as before.
export function doneWeeksNoteHTML(doneWeeks) {
  const weeks = Number(doneWeeks);
  if (!Number.isFinite(weeks) || weeks <= 0) return '';
  // One decimal, as the plan score writes it; a sliver is named, never dropped.
  const n = Math.round(weeks * 10) / 10;
  const shown = n === 0 ? 'under 0.1' : String(n);
  return `<span class="hint d-block" data-done-weeks>${shown} ${n === 1 ? 'week' : 'weeks'} already done on work in flight ${n === 1 ? 'is' : 'are'} not counted</span>`;
}
