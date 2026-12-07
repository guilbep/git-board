import { test } from 'node:test';
import assert from 'node:assert/strict';
import { firstFile, groups, lineKey, statusWord, total, type ChangedFile } from './diff.ts';

const file = (path: string, over: Partial<ChangedFile> = {}): ChangedFile => ({ path, status: 'changed', added: 1, deleted: 1, blob: 'b', ...over });

test('the groups: To review, Large, Generated, empty ones left out', () => {
  const g = groups([file('gen.pb.go', { generated: true, large: true }), file('a.go'), file('big.sql', { large: true })]);
  assert.deepEqual(g.map((x) => `${x.title}:${x.files.map((f) => f.path).join(',')}`), ['To review:a.go', 'Large:big.sql', 'Generated:gen.pb.go']);
  assert.deepEqual(groups([file('a.go')]).map((x) => x.key), ['review']);
  assert.deepEqual(groups([]), []);
});

test('the first file opened, the totals, a line’s address, the status', () => {
  assert.equal(firstFile([file('big', { large: true }), file('a')]), 'a');
  assert.equal(firstFile([file('big', { large: true })]), 'big');
  assert.equal(firstFile([]), '');
  assert.deepEqual(total([file('a', { added: 3, deleted: 1 }), file('b', { added: 2, deleted: 0 })]), [5, 1]);
  assert.equal(lineKey({ op: '-', old: 7, text: '' }), 'old:7');
  assert.equal(lineKey({ op: ' ', old: 7, new: 9, text: '' }), 'new:9');
  assert.equal(statusWord(file('b', { status: 'renamed', from: 'a' })), 'renamed from a');
  assert.equal(statusWord(file('b', { status: 'added' })), 'added');
});
