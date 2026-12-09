// The Usage page's per-user table reads the fields the server's usage report
// sends. The field names are taken from the Go struct, so a rename on either
// side fails here instead of showing "undefined" to an admin.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { usageUsersHTML } from '../app/js/analytics.js';

const goFields = () => {
  const src = readFileSync(new URL('../server/analytics.go', import.meta.url), 'utf8');
  const body = src.slice(src.indexOf('type userActivity struct'));
  return [...body.slice(0, body.indexOf('}')).matchAll(/json:"([A-Za-z]+)"/g)].map((m) => m[1]);
};

test('the per-user usage table shows every field the server sends', () => {
  const fields = goFields();
  assert.deepEqual([...fields].sort(), ['distinctEvents', 'events', 'lastSeen', 'plansTouched', 'user']);
  const row = { user: 'atlas-manager', events: 41, distinctEvents: 7, plansTouched: 3, lastSeen: '2026-12-08T10:05:00Z' };
  assert.deepEqual(Object.keys(row).sort(), [...fields].sort());
  const html = usageUsersHTML([row]);
  assert.doesNotMatch(html, /undefined|Invalid Date|NaN/);
  assert.match(html, /<td>atlas-manager<\/td><td>41<\/td><td>7<\/td><td>3<\/td>/);
  assert.match(html, new RegExp(new Date(row.lastSeen).toLocaleString().replace(/[.*+?^${}()|[\]\\]/g, '\\$&')));
});

test('a user row with a missing or unreadable value says so instead of printing undefined', () => {
  const html = usageUsersHTML([{ user: 'beacon-lead', events: 2 }, { user: 'x', events: 1, distinctEvents: 1, plansTouched: 0, lastSeen: 'not a time' }]);
  assert.doesNotMatch(html, /undefined|Invalid Date|NaN/);
  assert.match(html, /<td>beacon-lead<\/td><td>2<\/td><td>—<\/td><td>—<\/td>\s*<td class="hint">not recorded<\/td>/);
  assert.match(html, /<td>x<\/td><td>1<\/td><td>1<\/td><td>0<\/td>\s*<td class="hint">not recorded<\/td>/);
});

test('an empty range says there was no activity', () => {
  assert.match(usageUsersHTML([]), /no user activity in this range/);
  assert.match(usageUsersHTML(undefined), /no user activity in this range/);
});
