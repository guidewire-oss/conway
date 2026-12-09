import test from 'node:test';
import assert from 'node:assert/strict';

// auth.js and modal.js touch the browser at import; the panel's HTML builders
// are pure, so they are loaded with those two stubbed.
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

const source = readFileSync(new URL('../app/js/apitokens.js', import.meta.url), 'utf8')
  .replace(/^import .*$/gm, '')
  .replace(/export /g, '');
const scope = vm.createContext({
  esc: (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c])),
  hasRole: (r) => scope.roles.includes(r), roles: ['manager'],
});
vm.runInContext(source + '\nthis.api = { tokenRowHTML, tokensTableHTML, newTokenHTML, tokensPanelHTML, tokensUnreadHTML, TOKEN_EXPIRY_CHOICES };', scope);
const { tokenRowHTML, tokensTableHTML, newTokenHTML, tokensPanelHTML, tokensUnreadHTML, TOKEN_EXPIRY_CHOICES } = scope.api;

const NOW = 1_800_000_000;
const token = (over = {}) => ({ id: 7, name: 'report job', prefix: 'cwy_ab12cd34', createdAt: NOW - 86400, expiresAt: NOW + 3 * 86400, lastUsedAt: 0, ...over });

// specs/037-api-access-tokens.md:98: the list identifies a token by name and
// prefix and never carries the token.
test('a token row shows its name, prefix, expiry and last use', () => {
  const html = tokenRowHTML(token(), NOW, false);
  assert.match(html, /report job/);
  assert.match(html, /<code>cwy_ab12cd34…<\/code>/);
  assert.match(html, /\(3 days\)/);
  assert.match(html, />never</);
  assert.match(html, /data-revoke-token="7"/);
  assert.match(html, /aria-label="Revoke the access token report job"/);
});

test('a token row says when it was last used and when it has expired', () => {
  // Created ten days ago, used two days ago: the last-use cell must show the
  // second date, which a renderer reading the wrong field would not.
  const iso = (unix) => new Date(unix * 1000).toISOString().slice(0, 10);
  const used = tokenRowHTML(token({ createdAt: NOW - 10 * 86400, lastUsedAt: NOW - 2 * 86400 }), NOW, false);
  assert.notEqual(iso(NOW - 10 * 86400), iso(NOW - 2 * 86400));
  assert.match(used, new RegExp(`<td>${iso(NOW - 2 * 86400)}</td>\\s*<td class="text-end">`));
  assert.match(tokenRowHTML(token({ expiresAt: NOW - 1 }), NOW, false), />expired</);
  assert.match(tokenRowHTML(token({ expiresAt: NOW + 86400 }), NOW, false), /\(1 day\)/);
});

test('a token name is escaped', () => {
  const html = tokenRowHTML(token({ name: '<img src=x onerror=1>' }), NOW, false);
  assert.ok(!html.includes('<img'));
  assert.match(html, /&lt;img/);
});

test('the administrator list names each owner; a person\'s own list does not', () => {
  assert.match(tokensTableHTML([token({ owner: 'someone' })], NOW, true), /<th>Owner<\/th>[\s\S]*<td>someone<\/td>/);
  assert.ok(!tokensTableHTML([token({ owner: 'someone' })], NOW, false).includes('Owner'));
  assert.match(tokensTableHTML([], NOW), /No access tokens yet/);
});

// specs/037-api-access-tokens.md:64: the token is shown once, with that said.
test('a new token is shown once with a warning and a copy control', () => {
  const html = newTokenHTML({ name: 'assistant', token: 'cwy_secretvalue' });
  assert.match(html, /Copy this token now/);
  assert.match(html, /will not be shown again/);
  assert.match(html, /readonly value="cwy_secretvalue"/);
  assert.match(html, /id="token-copy"/);
});

test('the panel says tokens are read-only and offers bounded expiries', () => {
  const html = tokensPanelHTML();
  assert.match(html, /<b>read-only<\/b>/);
  assert.deepEqual([...TOKEN_EXPIRY_CHOICES], [7, 30, 90]);
  assert.ok(Math.max(...TOKEN_EXPIRY_CHOICES) <= 90, 'no choice past the server cap');
  assert.match(html, /<option value="30" selected>/);
  assert.ok(!html.includes('token-list-all'), 'a manager sees only their own');
  scope.roles = ['admin'];
  assert.match(tokensPanelHTML(), /id="token-list-all"/);
  scope.roles = ['manager'];
});

// A list that could not be read says so and offers the retry.
test('an unread list gives the reason, escaped, and a retry', () => {
  const html = tokensUnreadHTML('<b>offline</b>');
  assert.match(html, /role="alert"/);
  assert.match(html, /could not be read: &lt;b&gt;offline&lt;\/b&gt;</);
  assert.ok(!html.includes('<b>'));
  assert.match(html, /data-retry-tokens/);
});
