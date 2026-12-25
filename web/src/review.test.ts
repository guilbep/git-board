// Run with: node --test src/review.test.ts
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { editable, openThreads, placed, ranges, threadsOf, verbOf } from './review.ts';
import type { IssueEvent, Review } from './api/types.ts';
import type { CycleThread } from './api/cycletypes.ts';

const person = (login: string) => ({ id: login, name: login, login });

const ev = (id: string, who: string, review?: Review, body = ''): IssueEvent => ({
  kind: 'comment',
  id,
  author: person(who),
  at: '2026-10-18T10:00:00Z',
  body,
  ...(review && { review }),
});

test('threadsOf puts replies under their first comment, resolved from it', () => {
  const anchor = { path: 'a.txt', line: 3, side: 'new' as const, commit: 'c1' };
  const events = [
    ev('r1', 'ann', { ...anchor, resolved: true }),
    ev('plain', 'bob'),
    ev('s1', 'bob', { state: 'APPROVE', commit: 'c1' }),
    ev('r2', 'bob', { ...anchor, reply_to: 'r1' }),
    ev('lost', 'bob', { ...anchor, reply_to: 'gone' }),
  ];
  const th = threadsOf(events);
  assert.equal(th.length, 2);
  assert.equal(th[0]!.root.id, 'r1');
  assert.deepEqual(th[0]!.replies.map((e) => e.id), ['r2']);
  assert.equal(th[0]!.resolved, true);
  // a reply whose first comment isn't here stands alone
  assert.equal(th[1]!.root.id, 'lost');
});

test('editable: a review comment goes to the pull request, its edits never do', () => {
  assert.equal(editable(ev('plain', 'ann')), true);
  assert.equal(editable(ev('line', 'ann', { path: 'a', line: 1, side: 'new', commit: 'c1' })), false);
  assert.equal(editable(ev('pr', 'ann', { pr: 'github.com/o/r#26' })), false);
});

test('verbOf names a pull request’s own comment', () => {
  assert.equal(verbOf(ev('plain', 'ann')), 'commented');
  assert.equal(verbOf(ev('pr', 'ann', { pr: 'github.com/o/r#26' })), 'commented on pull request #26');
  assert.equal(verbOf(ev('ok', 'ann', { state: 'APPROVE', commit: 'c1', pr: 'github.com/o/r#26' })), 'approved');
  assert.equal(verbOf({ ...ev('d', 'ann'), kind: 'created' }), 'opened');
});

test('a thread is under its line where the branch has it now, and says why it is not', () => {
  const say = (id: string, review: object) => ({ kind: 'comment', id, author: { name: 'ann' }, at: '', review }) as unknown as IssueEvent;
  const threads = threadsOf([
    say('a', { path: 'x.go', line: 3, side: 'new', commit: 'c1c1c1c1' }), say('b', { path: 'x.go', line: 9, side: 'new', commit: 'c1c1c1c1' }),
    say('c', { path: 'y.go', line: 2, side: 'old', commit: 'c2c2c2c2' }), say('d', { path: 'x.go', line: 4, side: 'new', commit: 'c2c2c2c2' }),
  ]);
  const at = (id: string, more: object) => ({ id, path: '', side: 'new', line: 0, by: '', at: '', body: '', replies: 0, ...more }) as unknown as CycleThread;
  const now = [at('a', { head_line: 5 }), at('b', { changed: true }), at('c', {}), at('d', { head_line: 4, resolved: true })];
  assert.deepEqual(placed(threads, now).map((p) => [p.thread.root.id, p.line, p.where]), [
    ['a', 'new:5', 'now line 5'], ['b', '', 'the line changed since, written at c1c1c1c'], ['c', '', 'written at c2c2c2c'], ['d', 'new:4', ''],
  ]);
  // one commit's view: its own comments, where they were written
  assert.deepEqual(placed(threads, now, 'c2c2c2c2').map((p) => [p.thread.root.id, p.line]), [['c', 'old:2'], ['d', 'new:4']]);
  assert.deepEqual(openThreads(now).map((t) => t.id), ['a', 'b', 'c']);
  assert.deepEqual(openThreads(undefined), []);
});

test('the ranges are since each reviewer, the latest first, then one commit', () => {
  const r = (by: string, commit: string, after: number, more = {}) => ({ state: 'COMMENT' as const, by, at: '', commit, body: '', after, on_branch: true, ...more });
  const got = ranges(
    [r('ann', 'aaaaaaaa1', 3), r('bob', 'aaaaaaaa1', 3), r('ann', 'bbbbbbbb1', 1, { agent: { role: 'reviewer' } }), r('eve', 'cccccccc1', 0, { on_branch: false }), r('ann', 'dddddddd1', 0, { agent: { role: 'security' } })],
    [{ sha: 'dddddddd1', subject: 'last', added: 1, removed: 0 }],
    'dddddddd1',
  );
  assert.deepEqual(got.since.map((x) => [x.label, !!x.none]), [
    ['Since the review by the security agent, for ann, ddddddd: nothing new', true],
    ['Since the review by eve, ccccccc: the branch was written again', false],
    ['Since the review by the reviewer agent, for ann, bbbbbbb: 1 commit', false],
    ['Since the review by bob, aaaaaaa: 3 commits', false],
  ]);
  assert.deepEqual(got.commits, [{ key: 'commit:dddddddd1', label: 'ddddddd last' }]);
});
