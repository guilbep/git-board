// Run with: node --test src/forgestate.test.ts
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { forgeKind, forgeState, keptBack, oneRunWords } from './forgestate.ts';

const gitlab = { name: 'GitLab', url: 'https://gitlab.example.org/team/app/-/issues/1', number: '1' };
const github = { name: 'GitHub', url: 'https://github.com/team/app/issues/2771', number: '2771' };

test('the shape from the forge', () => {
  assert.equal(forgeKind(github), 'github');
  assert.equal(forgeKind(gitlab), 'gitlab');
  assert.equal(forgeKind({ name: 'git.example.org', url: 'https://git.example.org/x' }), 'other');
});

test('nothing waiting: the bare icon, in sync', () => {
  assert.deepEqual(forgeState(github, 0), { kind: 'github', badge: null, n: 0, incoming: 0, label: 'GitHub #2771: in sync' });
});

test('changes to send: the count, said', () => {
  assert.deepEqual(forgeState(gitlab, 6), { kind: 'gitlab', badge: 'count', n: 6, incoming: 0, label: 'GitLab #1: 6 changes wait to be sent' });
  assert.equal(forgeState(gitlab, 1).label, 'GitLab #1: 1 change waits to be sent');
});

test('a run going, out of reach, changed on both sides', () => {
  assert.equal(forgeState(gitlab, 6, { running: true }).badge, 'syncing');
  assert.equal(forgeState(gitlab, 0, { left: 'no token' }).label, 'GitLab #1: out of reach (no token)');
  assert.equal(forgeState(gitlab, 0, { conflict: true }).badge, 'conflict');
  assert.equal(forgeState(gitlab, 0, { conflict: true }).label, 'GitLab #1: changed here and there since the last sync');
  // as the server sends a forge with nothing to say
  assert.equal(forgeState(gitlab, 0, { left: undefined, conflict: undefined }).badge, null);
});

test('out of reach wins over a count and a run', () => {
  assert.equal(forgeState(gitlab, 6, { running: true, left: 'timeout', conflict: true }).badge, 'unreachable');
  assert.equal(forgeState(gitlab, 6, { running: true, conflict: true }).badge, 'conflict');
});

// as the server tallies (forges.go add): an issue pulled is changed once,
// changes counts its operations; one sent is changed and its changes
const way = (changed = 0, changes = 0) => ({ issues: 0, changed, comments: 0, edits: 0, changes });
const tally = (o: { to?: number; from?: number; conflicts?: number; left?: string } = {}) => ({
  to: way(o.to ? 1 : 0, o.to), from: way(o.from ? 1 : 0, o.from), linked: 1, stays_local: 0, conflicts: o.conflicts ?? 0, assignable: 0, warnings: 0, errors: 0, held: 0, lines: [], ...(o.left ? { left: o.left } : {}),
});
const bridges = [{ name: 'gh', target: 'github', host: 'github.com', path: 'team/app' }, { name: 'gl', target: 'gitlab', host: 'gitlab.example.org' }];
const job = (o: { state?: 'running' | 'done' | 'failed' | undefined; dry?: boolean | undefined; ended?: string | undefined; bridges?: Record<string, ReturnType<typeof tally>> } = {}) => ({
  dry_run: o.dry ?? false, mode: 'sync' as const, state: o.state ?? 'done', started: '2026-10-30T10:00:00Z', names: ['gh', 'gl'], bridges: o.bridges ?? {}, errors: 0, ...(o.ended ? { ended: o.ended } : {}),
});
const check = (bridges: Record<string, ReturnType<typeof tally>>, o: { dry?: boolean; ended?: string } = {}) => ({ dry_run: o.dry ?? true, writes: 0, errors: 0, bridges, ended: o.ended ?? '2026-10-30T10:05:00Z' });

test('changes that came in with the last sync: on its own, and beside a count', () => {
  assert.deepEqual(forgeState(gitlab, 0, { incoming: 3 }), { kind: 'gitlab', badge: 'count', n: 0, incoming: 3, label: 'GitLab #1: 3 changes came in with the last sync' });
  assert.equal(forgeState(gitlab, 6, { incoming: 1 }).label, 'GitLab #1: 6 changes wait to be sent, 1 change came in with the last sync');
  assert.equal(forgeState(gitlab, 6, { incoming: 1, running: true }).badge, 'syncing');
});

const ended = (o: Partial<Parameters<typeof oneRunWords>[0]>) => oneRunWords({ state: 'done', way: 'push', steps: [], tallies: [], ...o }, 3);

test("one issue's run, said: sent with the count, put on, refreshed, nothing", () => {
  assert.equal(ended({ report: { created: 0, updated: 0, unchanged: 0, posted: 0, pushed: 1 } }), 'Sent: 3 changes.');
  assert.equal(ended({ report: { created: 0, updated: 0, unchanged: 0, posted: 2, pushed: 0 } }), 'Put on 2 forges.');
  assert.equal(ended({ way: 'pull', report: { created: 0, updated: 1, unchanged: 0, posted: 0, pushed: 0 } }), 'Refreshed: the forges’ changes came in.');
  assert.equal(ended({ way: 'pull' }), 'Refreshed: nothing new on the forges.');
  assert.equal(ended({}), 'Nothing to send: the forges have it all.');
});

test("one issue's run, refused: failed, left out, held, a field refused", () => {
  assert.equal(ended({ state: 'failed', error: 'no token' }), 'Not synced: no token.');
  assert.equal(ended({ steps: [{ forge: 'gh', what: 'left', line: 'posting account: 401' }] }), 'gh was left out: posting account: 401.');
  assert.match(ended({ steps: [{ forge: 'gh', what: 'held', line: 'x' }] }), /^Not put on gh: .*needs consent/);
  assert.match(ended({ steps: [{ forge: 'gh', what: 'kept', line: 'x' }] }), /^Kept off gh: .*not public/);
  const refused = { what: 'warning: x', n: 1, examples: [{ what: 'warning', line: 'github.com/o/r refused labels "secret"' }] };
  assert.equal(ended({ report: { created: 0, updated: 0, unchanged: 0, posted: 0, pushed: 1 }, tallies: [refused] }), 'Sent: 3 changes. Refused: github.com/o/r refused labels "secret".');
});

test('what a run kept back is said with how to let it go, from there', () => {
  const steps = [{ forge: 'gh', what: 'pushed', line: 'x' }, { forge: 'gh', what: 'held', line: 'x' }, { forge: 'gl', what: 'left', line: '403' }];
  assert.deepEqual(keptBack(steps, 'Tick the box.'), ['Not put on gh: a first sync there, or many issues at once, needs consent. Tick the box.', 'gl was left out: 403.']);
});

test("one issue's send: stopped at its look, and what waits for the next question", () => {
  assert.equal(ended({ state: 'stopped', checking: true }), 'Stopped. Nothing was sent.');
  assert.equal(ended({ state: 'stopped' }), 'Stopped. What was sent stays sent.');
  const report = { created: 0, updated: 0, unchanged: 0, posted: 0, pushed: 1 };
  assert.equal(ended({ report, unsent: ['1 newer change waits: the next sync asks about it'] }), 'Sent: 3 changes. 1 newer change waits: the next sync asks about it.');
});
