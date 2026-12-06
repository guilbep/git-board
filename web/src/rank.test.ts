import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Issue } from './api/types.ts';
import { rankBetween, rankLabels, rankOf, ranksFor } from './rank.ts';

const card = (id: string, rank?: number | string): Issue => ({
  id, title: id, shown_title: id, status: 'open', labels: rank === undefined ? [] : [`rank:${rank}`], updated_at: '', created_at: '', comments: 0, version: '',
});
const ranks = (w: { issue: Issue; rank: number }[]) => w.map((x) => `${x.issue.id}=${x.rank}`);

test('rankBetween: the midpoint, a step past an end, 0 alone', () => {
  assert.equal(rankBetween(1024, 2048), 1536);
  assert.equal(rankBetween(undefined, 1024), 0);
  assert.equal(rankBetween(1024, undefined), 2048);
  assert.equal(rankBetween(), 0);
});

test('rankOf reads the first rank label, a number only', () => {
  assert.equal(rankOf(card('a', 1.5)), 1.5);
  assert.equal(rankOf(card('a')), undefined);
  assert.equal(rankOf(card('a', 'x')), undefined);
  assert.equal(rankOf({ ...card('a'), labels: ['rank:3', 'rank:9'] }), 3);
});

test('ranksFor: a ranked lane gets one write, the dragged card', () => {
  const [a, b, c] = [card('a', 0), card('b', 1024), card('c', 2048)];
  // the third card above the first
  assert.deepEqual(ranks(ranksFor([a, b, c], c, 0)), ['c=-1024']);
  // the first card between the second and the third
  assert.deepEqual(ranks(ranksFor([a, b, c], a, 2)), ['a=1536']);
  // the first card at the bottom
  assert.deepEqual(ranks(ranksFor([a, b, c], a, 3)), ['a=3072']);
  // from another lane, between a and b
  assert.deepEqual(ranks(ranksFor([a, b, c], card('x'), 1)), ['x=512']);
});

test('ranksFor: a drop among cards with no rank ranks every card above it', () => {
  const [a, b, c] = [card('a'), card('b'), card('c')];
  assert.deepEqual(ranks(ranksFor([a, b, c], c, 0)), ['c=0']);
  assert.deepEqual(ranks(ranksFor([a, b, c], a, 3)), ['b=0', 'c=1024', 'a=2048']);
  // ranked cards first, as the server sorts: the unranked above go after them
  const [r, u] = [card('r', 100), card('u')];
  assert.deepEqual(ranks(ranksFor([r, u, card('v')], card('x'), 2)), ['u=1124', 'x=2148']);
});

test('ranksFor keeps the order: each write between its neighbours', () => {
  const lane = [card('a', 10), card('b', 20), card('c'), card('d')];
  const w = ranksFor(lane, lane[3]!, 1);
  assert.deepEqual(ranks(w), ['d=15']);
});

test('rankLabels: every rank label out, the new one in', () => {
  assert.deepEqual(rankLabels({ ...card('a'), labels: ['rank:1', 'rank:2', 'prio:p1'] }, 1.5), { add: ['rank:1.5'], remove: ['rank:1', 'rank:2'] });
  assert.deepEqual(rankLabels(card('a', 7), 7), { add: ['rank:7'], remove: [] });
});
