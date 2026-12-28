import assert from 'node:assert/strict';
import { test } from 'node:test';
import { sealMark } from './seal.ts';

const good = { state: 'good' as const, by: 'alice' };
const none = { state: 'none' as const };

test('a change says who signed it, and a plain comment without a signature says nothing', () => {
  assert.equal(sealMark({ kind: 'comment' }), null); // nobody can sign here
  assert.equal(sealMark({ kind: 'comment', seal: none }), null);
  assert.equal(sealMark({ kind: 'comment', seal: good })?.text, 'signed');
  assert.equal(sealMark({ kind: 'comment', seal: { ...good, by: 'coder@alice', agent: 'coder' } })?.text, 'signed by the agent coder');
  assert.equal(sealMark({ kind: 'comment', seal: { state: 'bad', why: 'x' } })?.icon, 'warn');
  assert.match(sealMark({ kind: 'comment', seal: { state: 'unlisted', why: 'the project does not list the key' } })!.why, /does not list/);
});

test('a decision without a signature says so', () => {
  assert.equal(sealMark({ kind: 'comment', seal: none, meta: { 'signoff:status': 'qa' } })?.text, 'not signed');
  assert.equal(sealMark({ kind: 'comment', seal: none, meta: { 'review:state': 'COMMENT' } }), null);
  assert.equal(sealMark({ kind: 'labels', seal: none, added: ['risk:low'] })?.text, 'not signed');
  assert.equal(sealMark({ kind: 'labels', seal: none, added: ['status:qa'] }), null);
});

test('an edit that its author did not sign shows, on a signed text', () => {
  const v = { id: '1', author: { id: 'a', name: 'Alice' }, at: '', body: '' };
  const e = { kind: 'comment' as const, seal: good, edited: true };
  assert.equal(sealMark({ ...e, history: [{ ...v, seal: good }, { ...v, seal: none }] })?.text, 'the last edit is not signed');
  assert.equal(sealMark({ ...e, history: [{ ...v, seal: good }, { ...v, seal: good }] })?.text, 'signed');
});
