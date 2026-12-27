import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { HomePrograms } from '../api/home.ts';
import { waysOf } from './opening.ts';

const all: HomePrograms = { editors: [{ id: 'code', name: 'VS Code' }, { id: 'zed', name: 'Zed' }], terminals: [{ id: 'kitty', name: 'kitty' }], editor: 'zed', terminal: 'kitty', files: true };
const none: HomePrograms = { editors: [], terminals: [], editor: '', terminal: '', files: false, why: 'no desktop' };
const ways = (t: Partial<Parameters<typeof waysOf>[0]>, p: HomePrograms | null) => waysOf({ code: true, board: true, agent: false, forge: '', ...t }, p).map((w) => w.name);

test('the first way is the editor, and the board when there is none', () => {
  assert.deepEqual(ways({ agent: true, forge: 'github.com/a/b' }, all), ['Zed', 'kitty', 'Files', 'Board', 'Its tmux session', 'On github.com']);
  assert.deepEqual(ways({ agent: true }, none), ['Board']);
  assert.deepEqual(ways({ code: false }, all), ['Board']);
  assert.deepEqual(ways({}, null), ['Board']);
});
