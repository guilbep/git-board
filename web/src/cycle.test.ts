// Run with: node --test src/cycle.test.ts
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { SECURITY, kindOf, linesLabel, listOf, withSecurity } from './cycle.ts';

test('the rail is the list’s, else the default seven', () => {
  assert.deepEqual(listOf(undefined).map((s) => s.id), ['intent', 'risk', 'plan', 'tests', 'code', 'review', 'verify']);
  const steps = [{ id: 'intent', kind: 'intent', name: 'Intent' }, { id: 'qa', kind: 'signoff', name: 'QA', status: 'qa' }];
  assert.deepEqual(listOf({ steps } as never), steps);
});

test('a step’s kind as its number: a sign-off is 7', () => {
  assert.equal(kindOf({ id: 'review', kind: 'review', name: 'Review' }), 6);
  assert.equal(kindOf({ id: 'qa', kind: 'signoff', name: 'QA' }), 7);
});

test('a commit’s lines in words', () => {
  assert.equal(linesLabel(12, 3), '12 lines added, 3 removed');
  assert.equal(linesLabel(1, 0), '1 line added, 0 removed');
});

test('the security step goes after review, and its list back to none', () => {
  const seven = ['intent', 'risk', 'plan', 'tests', 'code', 'review'];
  assert.deepEqual(withSecurity(undefined, true, ['qa'], []), [...seven, 'security', 'verify']);
  assert.deepEqual(withSecurity(undefined, true, ['qa', 'uat'], ['uat']), [...seven, 'security', 'qa', 'uat']);
  assert.deepEqual(withSecurity(['code', 'review', 'qa'], true, ['qa'], []), ['code', 'review', 'security', 'qa']);
  assert.deepEqual(withSecurity(['code', 'security', 'qa'], false, ['qa'], []), ['code', 'qa']);
  assert.equal(withSecurity([...seven, 'security', 'verify'], false, ['qa'], []), undefined);
  assert.equal(kindOf({ id: 'security', kind: 'security', name: 'Security' }), SECURITY);
});
