import assert from 'node:assert/strict';
import { test } from 'node:test';
import { factsOf, kindOf, laneOf, laters, toLane, tomorrow, type Around } from './now.ts';
import type { Check, Issue, Pull } from './types.ts';

const issue = (more: Partial<Issue> = {}): Issue => ({ key: 'lab/maps#1', repo: 'lab/maps', number: 1, title: 't', html: '', open: true, pull: false, author: 'ada', assignees: [], labels: [], comments: 0, created: '', updated: '2026-01-02', ...more });
const label = (...names: string[]) => names.map((name) => ({ name, color: '' }));
const around = (more: Partial<Around> = {}): Around => ({ asked: false, me: (n) => n === 'me', now: '2026-01-03', ...more });
const pull = (checks: Check['is'][], more: Partial<Pull> = {}) => factsOf({ is: 'open', sha: 'a', conflicts: false, checks: checks.map((is, n) => ({ name: `c${n}`, is, url: '' })), ...more } as Pull);

test('what waits for a person, and what does not', () => {
  const mine = { author: 'me' };
  const given = { assignees: ['me'] };
  assert.equal(kindOf(issue(), around()), undefined);
  assert.equal(kindOf(issue({ ...mine, open: false }), around()), undefined);
  assert.equal(kindOf(issue({ pull: true }), around({ asked: true })), 'read');
  assert.equal(kindOf(issue(given), around()), 'do');
  assert.equal(kindOf(issue(mine), around()), 'going');
  assert.equal(kindOf(issue(mine), around({ facts: { last: 'ada' } })), 'answer');
  assert.equal(kindOf(issue(mine), around({ facts: { last: 'me' } })), 'going');
  assert.equal(kindOf(issue(given), around({ facts: { last: 'ada' }, answers: true })), 'do'); // your answer waits to be sent
  assert.equal(kindOf(issue(mine), around({ facts: { last: 'github-actions[bot]' } })), 'going');
  assert.equal(kindOf(issue(mine), around({ facts: { last: 'claude[bot]' } })), 'answer');
  const pr = issue({ ...mine, pull: true });
  assert.equal(kindOf(pr, around()), 'going'); // nothing known of it yet
  assert.equal(kindOf(pr, around({ facts: pull(['passed', 'skipped']) })), 'merge');
  assert.equal(kindOf(pr, around({ facts: pull([]) })), 'merge');
  assert.equal(kindOf(pr, around({ facts: pull(['passed', 'failed', 'running']) })), 'repair');
  assert.equal(kindOf(pr, around({ facts: { ...pull(['failed']), told: 'a' } })), 'going'); // the agent is at it
  assert.equal(kindOf(pr, around({ facts: { ...pull(['failed']), told: 'b' } })), 'repair'); // it came back, and failed again
  for (const f of [pull(['running']), pull([], { is: 'draft' }), pull([], { conflicts: true }), pull([], { blocked: 'x' }), pull([], { noChecks: 'x' })]) assert.equal(kindOf(pr, around({ facts: f })), 'going');
});

test('later ends at its hour, or when something happens', () => {
  const later = { until: '2026-01-04', updated: '2026-01-02' };
  const i = issue({ assignees: ['me'] });
  assert.equal(kindOf(i, around({ later })), 'later');
  assert.equal(kindOf(i, around({ later, now: '2026-01-05' })), 'do');
  assert.equal(kindOf({ ...i, updated: '2026-01-03' }, around({ later })), 'do');
  const t = new Date(tomorrow(new Date(2026, 0, 31, 23)));
  assert.deepEqual([t.getMonth(), t.getDate(), t.getHours()], [1, 1, 8]);
});

test('the steps of a board: read, and changed with its own names', () => {
  const at = (...l: string[]) => laneOf(issue({ labels: label(...l) }));
  assert.deepEqual([at(), at('status:backlog'), at('status:in-progress'), at('status::In review'), at('status:validated'), at('status:strange')], [0, 0, 1, 2, 3, 0]);
  assert.equal(laneOf(issue({ pull: true })), 2);
  assert.equal(laneOf(issue({ open: false, labels: label('status:ready') })), 3);
  const i = issue({ labels: label('bug', 'status:ready') });
  assert.deepEqual(toLane(i, 1, label('status:doing')), { add: label('status:doing'), drop: ['status:ready'] });
  assert.deepEqual(toLane(i, 2, []), { add: label('status:in-review'), drop: ['status:ready'] });
  assert.deepEqual(toLane(i, 2, label('status::qa')).add, label('status::qa'));
  assert.deepEqual(toLane(i, 0, []), { add: [], drop: [] });
  assert.deepEqual(toLane(i, 3, []), { add: [], drop: [] });
  assert.deepEqual(toLane(i, 3, label('status:done')), { add: label('status:done'), drop: ['status:ready'] });
});

test('later is a day a person means', () => {
  const words = (d: Date) => laters(d).map((l) => l.word);
  assert.deepEqual(words(new Date(2026, 11, 31, 9)), ['Tonight', 'Tomorrow', 'Monday', 'In a month']); // a Thursday
  assert.deepEqual(words(new Date(2027, 0, 3, 20)), ['Tomorrow', 'Next Monday', 'In a month']); // Sunday evening: tomorrow is Monday
  const monday = new Date(laters(new Date(2027, 0, 4, 9)).find((l) => l.word === 'Monday')!.until);
  assert.deepEqual([monday.getDate(), monday.getHours()], [11, 8]); // on a Monday: the next one
});
