// apitokens.js — the access tokens panel (specs/037-api-access-tokens.md:148).
// A person creates a named, expiring token for a program, copies it once, and
// revokes it here. Tokens are read-only and are managed only from the browser.
import { authFetch, hasRole } from './auth.js';
import { openModal, closeModal } from './modal.js';
import { esc } from './order.js';

const DAY = 86400;
export const TOKEN_NAME_MAX = 60;
export const TOKEN_EXPIRY_CHOICES = [7, 30, 90];

const day = (unix) => new Date(unix * 1000).toISOString().slice(0, 10);

// tokenRowHTML is one token in the list. now is unix seconds.
export function tokenRowHTML(token, now, showOwner) {
  const expired = token.expiresAt <= now;
  const left = Math.ceil((token.expiresAt - now) / DAY);
  const expiry = expired
    ? '<span class="badge bg-secondary-subtle text-secondary-emphasis">expired</span>'
    : `${day(token.expiresAt)} <span class="hint">(${left} day${left === 1 ? '' : 's'})</span>`;
  const used = token.lastUsedAt ? day(token.lastUsedAt) : '<span class="hint">never</span>';
  return `<tr>
    <td>${esc(token.name)}</td>${showOwner ? `<td>${esc(token.owner || '')}</td>` : ''}
    <td><code>${esc(token.prefix)}…</code></td>
    <td>${day(token.createdAt)}</td><td>${expiry}</td><td>${used}</td>
    <td class="text-end"><button type="button" class="btn btn-outline-danger btn-sm" data-revoke-token="${token.id}" aria-label="Revoke the access token ${esc(token.name)}">Revoke</button></td>
  </tr>`;
}

// tokensTableHTML is the list, or a line saying there is none.
export function tokensTableHTML(tokens, now, showOwner = false) {
  if (!tokens.length) return '<p class="hint mb-0">No access tokens yet.</p>';
  return `<div class="table-responsive"><table class="table table-sm align-middle mb-0">
    <thead><tr><th>Name</th>${showOwner ? '<th>Owner</th>' : ''}<th>Token</th><th>Created</th><th>Expires</th><th>Last used</th><th></th></tr></thead>
    <tbody>${tokens.map((t) => tokenRowHTML(t, now, showOwner)).join('')}</tbody></table></div>`;
}

// newTokenHTML shows a token the one time it is available.
export function newTokenHTML(made) {
  return `<div class="alert alert-warning mb-3" role="status">
    <p class="mb-2"><b>Copy this token now.</b> It is not stored and will not be shown again. If you lose it, revoke it and create another.</p>
    <div class="input-group">
      <input class="form-control font-monospace" id="token-new-value" aria-label="New access token ${esc(made.name)}" readonly value="${esc(made.token)}">
      <button type="button" class="btn btn-primary" id="token-copy">Copy</button>
    </div>
    <p class="hint mb-0 mt-2" id="token-copy-status" aria-live="polite"></p>
  </div>`;
}

export function tokensPanelHTML() {
  return `<div class="modal-box">
    <div class="modal-head"><h2>API access tokens</h2><button type="button" class="btn btn-secondary" id="tokens-close" aria-label="Close access tokens">✕</button></div>
    <p>An access token lets a program, such as an AI assistant's tool server or a report script, read your plans as you. Tokens are <b>read-only</b>: they can read and run schedules and what-ifs, and can never change saved data. <button type="button" class="btn btn-link p-0 docs-link" data-docs="api-tokens">How tokens work</button></p>
    <form id="token-form" class="row g-2 align-items-end mb-3">
      <div class="col-sm-6"><label class="form-label" for="token-name">Name</label>
        <input class="form-control" id="token-name" required placeholder="The program that will use it"></div>
      <div class="col-sm-3"><label class="form-label" for="token-days">Expires in</label>
        <select class="form-select" id="token-days">${TOKEN_EXPIRY_CHOICES.map((d) => `<option value="${d}"${d === 30 ? ' selected' : ''}>${d} days</option>`).join('')}</select></div>
      <div class="col-sm-3"><button type="submit" class="btn btn-primary w-100" id="token-create">Create token</button></div>
    </form>
    <p id="token-status" class="mb-2" role="status" aria-live="polite"></p>
    <div id="token-new"></div>
    <h3 class="h6">Your tokens</h3>
    <div id="token-list"><p class="hint">Loading…</p></div>
    ${hasRole('admin') ? '<h3 class="h6 mt-3">Everyone\'s tokens</h3><div id="token-list-all"><p class="hint">Loading…</p></div>' : ''}
  </div>`;
}

const status = (ov, message, error = false) => {
  const el = ov.querySelector('#token-status');
  el.textContent = message;
  el.classList.toggle('text-danger', error);
  el.setAttribute('role', error ? 'alert' : 'status');
};

// Each opening gets a number. Work started in an earlier opening checks it
// before touching the panel, so a slow answer cannot write a token, a status
// or a list into a panel the person has since closed and reopened.
let opening = 0;

export const tokensUnreadHTML = reason =>
  `<p class="text-danger mb-2" role="alert">The access tokens could not be read: ${esc(String(reason).slice(0, 200))}</p>` +
  '<button type="button" class="btn btn-outline-primary btn-sm" data-retry-tokens>Try again</button>';

async function refresh(ov) {
  const mine = opening;
  const now = Math.floor(Date.now() / 1000);
  const load = async (query, host, showOwner) => {
    if (!host) return;
    let html;
    try {
      const r = await authFetch('/api/tokens' + query);
      html = r.ok ? tokensTableHTML((await r.json()).tokens || [], now, showOwner) : tokensUnreadHTML(await r.text());
    } catch {
      // The request never got an answer: say so and offer the retry, instead
      // of leaving "Loading…" on screen for good.
      html = tokensUnreadHTML('Conway could not be reached. Check your connection.');
    }
    if (mine === opening) host.innerHTML = html;
  };
  await Promise.all([
    load('', ov.querySelector('#token-list'), false),
    load('?all=1', ov.querySelector('#token-list-all'), true),
  ]);
}

async function create(ov) {
  const mine = opening;
  const name = ov.querySelector('#token-name');
  // Counted the way the server counts: characters, so an emoji is one.
  if ([...name.value.trim()].length > TOKEN_NAME_MAX) {
    status(ov, `Give the token a name of at most ${TOKEN_NAME_MAX} characters.`, true);
    return;
  }
  // One creation at a time: a second press while the first is in flight could
  // otherwise end by clearing the token the first one had just shown.
  const button = ov.querySelector('#token-create');
  if (button.disabled) return;
  button.disabled = true;
  try { await createOne(ov, mine, name); } finally { if (mine === opening) button.disabled = false; }
}

async function createOne(ov, mine, name) {
  let r;
  try {
    r = await authFetch('/api/tokens', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: name.value, expiresInDays: Number(ov.querySelector('#token-days').value) }),
    });
  } catch {
    // No answer is not a refusal: the token may have been created and its
    // value lost with the answer. Say so, and show the list so it can be seen.
    if (mine === opening) {
      // An earlier token still on show is not the one this message is about.
      ov.querySelector('#token-new').innerHTML = '';
      status(ov, 'Conway could not be reached, so it is not known whether the token was created. If it appears in the list below, revoke it and create another: its value cannot be shown again.', true);
      await refresh(ov);
    }
    return;
  }
  if (mine !== opening) return; // the panel was closed meanwhile; the token is listed next time
  if (!r.ok) { status(ov, (await r.text()).slice(0, 240), true); return; }
  const made = await r.json();
  if (mine !== opening) return;
  ov.querySelector('#token-new').innerHTML = newTokenHTML(made);
  const value = ov.querySelector('#token-new-value');
  ov.querySelector('#token-copy').addEventListener('click', async () => {
    const note = ov.querySelector('#token-copy-status');
    try { await navigator.clipboard.writeText(value.value); note.textContent = 'Copied.'; } catch {
      value.select(); note.textContent = 'Copy was blocked by the browser. The token is selected: copy it with your keyboard.';
    }
  });
  name.value = '';
  status(ov, `Created "${made.name}".`);
  value.focus(); value.select();
  await refresh(ov);
}

async function revoke(ov, button) {
  if (button.dataset.confirm !== '1') { // a second press, so a slip does not cut a program off
    button.dataset.confirm = '1'; button.textContent = 'Revoke now?';
    return;
  }
  const mine = opening;
  let r;
  try {
    r = await authFetch('/api/tokens/' + button.dataset.revokeToken, { method: 'DELETE' });
  } catch {
    if (mine === opening) status(ov, 'The token was not revoked: Conway could not be reached. Check your connection and try again.', true);
    return;
  }
  if (mine !== opening) return;
  status(ov, r.ok ? 'Token revoked. Programs using it are refused from now on.' : `The token could not be revoked: ${(await r.text()).slice(0, 200)}`, !r.ok);
  if (r.ok) ov.querySelector('#token-new').innerHTML = '';
  await refresh(ov);
}

export function openTokens() {
  let ov = document.getElementById('tokens-overlay');
  if (!ov) {
    ov = document.createElement('div');
    ov.id = 'tokens-overlay';
    document.body.appendChild(ov);
    // Wired once on the overlay, which outlives its contents: a listener per
    // opening would run twice and turn the confirming press into the revoke.
    ov.addEventListener('click', (ev) => {
      const button = ev.target.closest('[data-revoke-token]');
      if (button && ov.contains(button)) void revoke(ov, button);
      if (ev.target.closest('[data-retry-tokens]')) void refresh(ov);
    });
    // Every way of closing forgets the token on show: the Close button,
    // Escape and a click outside all end here.
    const forget = () => { opening++; const shown = ov.querySelector('#token-new'); if (shown) shown.innerHTML = ''; };
    ov.addEventListener('hidden.bs.modal', forget);
    ov.addEventListener('keydown', (ev) => { if (ev.key === 'Escape') forget(); });
  }
  opening++;
  ov.innerHTML = tokensPanelHTML();
  ov.querySelector('#tokens-close').addEventListener('click', () => { ov.querySelector('#token-new').innerHTML = ''; closeModal(ov); });
  ov.querySelector('#token-form').addEventListener('submit', (ev) => { ev.preventDefault(); void create(ov); });
  openModal(ov);
  void refresh(ov);
}
