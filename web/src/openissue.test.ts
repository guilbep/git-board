// Run with: node --test web/src/openissue.test.ts
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { isName } from './openissue.ts';

test('the palette opens an address, and searches for the rest', () => {
  const link = `https://x.ch/a/b#git-board-${'1f3c'.repeat(10)}`;
  for (const s of ['gitlab.epfl.ch/a/b#12', 'gitlab.lab.ch:8443/a/b#GB-1', 'x.ch/a/b!12', 'https://x.ch/a/b/-/issues/12#note_1', link]) assert.equal(isName(s), true, s);
  for (const s of ['parent:gitlab.epfl.ch/a/b#12', 'label:area/ui#1', 'docs/x#3', 'https://x.ch/a/b', '#12', 'crash']) assert.equal(isName(s), false, s);
});
