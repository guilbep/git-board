import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { IssueEvent } from '../api/types.ts';
import { partsOf } from './events.ts';

test('texts stand alone, and the changes between them are together', () => {
  const e = (id: string, kind: IssueEvent['kind'], more: Partial<IssueEvent> = {}): IssueEvent => ({ id, kind, author: { id: 'a', name: 'Ana' }, at: '2026-01-02T12:00:00Z', ...more });
  const parts = partsOf([
    e('1', 'created'), e('2', 'labels', { added: ['status:in-progress', 'bug'], removed: ['status:ready'] }), e('3', 'title', { was: 'Old', title: 'New' }), e('4', 'version'),
    e('5', 'comment'), e('6', 'status', { status: 'closed' }), e('7', 'status', { status: 'open' }), e('8', 'labels', { removed: ['prio:p1'] }),
  ]);
  assert.deepEqual(parts.map((p) => ('text' in p ? p.text.id : p.changes.map((c) => c.says))), [
    '1', ['set status to in progress, added label bug', 'changed the title, which was “Old”'],
    '5', ['closed it', 'opened it again', 'cleared prio, which was p1'],
  ]);
  assert.equal(new Set(parts.map((p) => p.key)).size, parts.length);
});
