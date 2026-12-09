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
