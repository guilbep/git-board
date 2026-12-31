import assert from 'node:assert/strict';
import test from 'node:test';
import { choices, count, matches, nameOf, none, same } from './filter.ts';
import type { Issue } from './types.ts';

const issue = (repo: string, labels: string[], author: string, ...assignees: string[]) => ({ repo, labels: labels.map((name) => ({ name, color: '' })), author, assignees }) as unknown as Issue;
const all = [issue('lab/maps', ['bug', 'ui'], 'ada'), issue('lab/maps', ['bug'], 'ben', 'ada'), issue('lab/data', ['ui'], 'ben'), issue('me/notes', [], 'me')];
const ownerOf = (r: string) => r.split('/')[0];
const left = (f: object) => all.filter((i) => matches(i, { ...none(), ...f }, ownerOf)).length;

test('every choice leaves fewer', () => {
  assert.equal(left({}), 4);
  assert.equal(left({ owner: 'lab' }), 3);
  assert.equal(left({ owner: 'me', repo: 'lab/maps' }), 2); // the repository says more
  assert.equal(left({ labels: ['bug', 'ui'] }), 1);
  assert.equal(left({ people: ['ada'] }), 2); // wrote it, or does it
});

test('the choices say how many are left, those that are on first', () => {
  const c = choices(all, { ...none(), repo: 'lab/maps', labels: ['ui'] }, ownerOf);
  assert.equal(c.left, 1);
  assert.deepEqual(c.labels.map((x) => `${x.name} ${x.left}`), ['ui 1', 'bug 1']);
  assert.deepEqual(c.repos.map((x) => `${x.name} ${x.left}`), ['lab/maps 1', 'lab/data 1']);
});

test('a name to keep it by, and the same filter whatever the order', () => {
  const f = { ...none(), owner: 'lab', labels: ['ui', 'bug'] };
  assert.equal(nameOf(f), 'lab, ui, bug');
  assert.equal(count(f), 2);
  assert.ok(same(f, { ...f, labels: ['bug', 'ui'] }));
});
