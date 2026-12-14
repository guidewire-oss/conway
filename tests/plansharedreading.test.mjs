import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { readyItemHTML } from '../app/js/readyqueueui.js';

// specs/042-plan-sharing.md:182 — AC 3.3a: every role reads a shared plan's
// reviews, queue, linked sheets, forecasts and assistant; the owner's controls
// are marked, hidden from a reader by one style rule, and each view says so.
const source = (name) => readFileSync(new URL(`../app/js/${name}.js`, import.meta.url), 'utf8');
const css = readFileSync(new URL('../app/css/style.css', import.meta.url), 'utf8');

test('one rule hides the owner\'s controls from a reader and shows the reader note', () => {
  assert.match(css, /body\.plan-not-owner \[data-owner-only\] \{ display: none !important; \}/);
  assert.match(css, /body\.plan-readonly \[data-edit-only\] \{ display: none !important; \}/);
  assert.match(css, /\[data-reader-note\] \{ display: none; \}/, 'the owner never sees the note');
  assert.match(css, /body\.plan-not-owner \[data-reader-note\] \{ display: block; \}/);
});

test('a queue item marks confirming and deciding as the owner\'s, and keeps its history for everyone', () => {
  const html = readyItemHTML({ initiative: 'Checkout redesign', state: 'ready', canRelease: true, reasons: [], checklist: [{ key: 'kit', label: 'Full kit' }] }, { periodStart: '2027-01-04' });
  assert.match(html, /<form data-ready-confirmation data-owner-only /);
  assert.match(html, /<details class="ready-decision[^"]*" data-owner-only>/);
  assert.doesNotMatch(html.match(/<details class="ready-history[\s\S]*$/)[0], /data-owner-only/, 'history is read by every role');
});

for (const [name, controls, says] of [
  ['readyqueueui', [], /confirm full kit or record a release or deferral/],
  ['executionui', ['id="execution-import" data-owner-only', 'class="weekly-new-action border-top my-3" data-owner-only', 'data-edit-only data-initiative='], /import evidence for this plan or record an action/],
  ['weeklyreview', ['<form data-action-transition data-owner-only', '<form id="weekly-completion" data-owner-only'], /prepare a preview of a review; nothing you prepare is saved\. Only its owner or an administrator can complete a review, or change an action's status/],
  ['prediction-history', ['<details data-prediction-save data-owner-only', '<form data-prediction-assess-form data-owner-only>', '<div data-forecast-registrations data-owner-only>'], null],
  ['portfolio-forecast', [], /record a prediction or compare one with outcomes/],
  ['planning-assistant', [], /ask in their own words, because that question is sent to an outside provider/],
  ['linksheets', ['data-owner-only data-check', 'data-owner-only data-pause', 'data-owner-only data-disconnect', '<form data-settings data-owner-only', '<details data-owner-only ${sources.every', 'data-owner-only data-apply'], /link, check, apply or change a linked sheet/],
]) {
  test(`${name}: the owner's controls are marked and a reader is told who can use them`, () => {
    const text = source(name);
    for (const control of controls) assert.ok(text.includes(control), control);
    if (says) {
      const note = text.match(/<p class="alert alert-secondary py-2" data-reader-note>([^<]*)<\/p>/);
      assert.ok(note, 'the view carries a reader note');
      assert.match(note[1], says);
      assert.match(note[1], /^You are reading a shared plan\. You can .*\. Only its owner or an administrator can .*\.$/);
    }
  });
}

test('a reader can prepare a review preview, which saves nothing', () => {
  const text = source('weeklyreview');
  assert.doesNotMatch(text, /weekly-controls[^>]*data-owner-only/, 'the preview controls are shown to every role (FR-008)');
});

test('who registered for a forecast is not requested for a reader', () => {
  const text = source('prediction-history');
  assert.match(text, /if\(!document\.body\.classList\.contains\('plan-not-owner'\)\)registrations=mountForecastRegistrations\(/, 'the route is the owner\'s, so a reader\'s page does not call it');
});

test('every role is offered every view of a plan', () => {
  const text = source('planui');
  assert.doesNotMatch(text, /OWNER_VIEWS/);
  for (const id of ['view-ready', 'view-execution', 'view-forecast', 'view-assistant', 'plan-linked-sheets']) {
    const at = text.indexOf(`id="${id}"`);
    assert.ok(at > 0, id);
    assert.doesNotMatch(text.slice(Math.max(0, at - 120), at), /owns \? `<button[^`]*$/, `${id} is not limited to the owner`);
  }
});
