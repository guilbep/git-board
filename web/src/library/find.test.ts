import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { HomeRepository } from '../api/home.ts';
import { choices, fromQuery, matches, sorted, toQuery, type Filter } from './find.ts';

const repo = (path: string, level: HomeRepository['level'], kind: string, languages: string[], stack: string[], changed = ''): HomeRepository => ({ path, state: 'read', open: 0, yours: 0, anyone: 0, level, changed, about: { kind, languages, stack } });
const all = [
  repo('lab/heat', 'code', 'map', ['Python'], ['Vue', 'MapLibre', 'Docker Compose'], '2026-02-01T00:00:00Z'),
  repo('lab/soil', 'issues', 'map', ['JavaScript'], ['Leaflet'], '2026-03-01T00:00:00Z'),
  repo('lab/book', 'code', 'form', ['Python'], ['Vue', 'Docker Compose']),
];
const none: Filter = { words: '', kind: '', tags: [], here: false };
const found = (f: Partial<Filter>) => all.filter((r) => matches(r, { ...none, ...f })).map((r) => r.path);

test('all the words, whatever they are in', () => {
  assert.deepEqual(found({}), ['lab/heat', 'lab/soil', 'lab/book']);
  assert.deepEqual(found({ words: ' python COMPOSE ' }), ['lab/heat', 'lab/book']);
  assert.deepEqual(found({ words: 'maps' }), ['lab/heat', 'lab/soil']);
  assert.deepEqual(found({ words: 'python', kind: 'map', here: true }), ['lab/heat']);
  assert.deepEqual(found({ tags: ['Vue', 'Leaflet'] }), []);
});

test('a button says what is left, and one that parts nothing is not there', () => {
  assert.deepEqual(choices(all, { ...none, kind: 'form' }), []);
  assert.deepEqual(choices(all, { ...none, tags: ['Python'] }), [{ tag: 'Python', left: 2 }, { tag: 'MapLibre', left: 1 }]);
});

test('the last changed is first, and the filter is in the address', () => {
  assert.deepEqual(sorted(all).map((r) => r.path), ['lab/soil', 'lab/heat', 'lab/book']);
  const f = { words: 'a b', kind: 'map', tags: ['Docker Compose', 'C++'], here: true };
  assert.deepEqual(fromQuery(toQuery(f)), f);
  assert.deepEqual(fromQuery('kind=toString'), none);
});
