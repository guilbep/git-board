import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { HomeRepository } from '../api/home.ts';
import { copyable, lacking } from './copies.ts';

const repo = (path: string, more: Partial<HomeRepository> = {}): HomeRepository => ({ path, state: 'read', open: 0, yours: 0, anyone: 0, level: 'code', origin: `github.com/${path}`, ...more });

test('a copy is wanted of what has code here, no copy, and another home than that forge', () => {
  const all = [repo('a/one'), repo('a/two', { copied: { copies: 1 } }), repo('a/fork', { fork: true }), repo('a/old', { archived: true }), repo('b/lab', { origin: 'GitLab.com/b/lab' }), repo('a/listed', { level: 'listed' }), repo('a/none', { origin: '' }), repo('a/bad', { state: 'broken' })];
  assert.deepEqual(copyable(all).map((r) => r.path), ['a/one', 'a/two', 'a/fork', 'a/old', 'b/lab']);
  const { can, first } = lacking(all, 'gitlab.com');
  assert.deepEqual(can.map((r) => r.path), ['a/one', 'a/fork', 'a/old']);
  assert.deepEqual(first, ['a/one']);
  assert.deepEqual(lacking(all, 'github.com').first, ['b/lab']);
});
