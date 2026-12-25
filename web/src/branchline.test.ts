// Run with: node --test src/branchline.test.ts
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { aheadWords, chipSays, colorOf, tail } from './branchline.ts';

test('a chip says the state and whose move, its color never alone', () => {
  assert.equal(chipSays({ name: 'fix/12/1-save', state: 'in review', turn: 'reviewer' }), 'fix/12/1-save: in review, a reviewer’s move');
  assert.equal(chipSays({ name: 'fix/12/1-save', state: 'merged' }), 'fix/12/1-save: merged');
  const color = (state: string, turn?: 'author' | 'reviewer' | 'machines' | 'anyone') => colorOf({ state, ...(turn && { turn }) });
  assert.deepEqual([color('checks fail', 'author'), color('draft', 'author'), color('in review', 'reviewer'), color('checks run', 'machines'), color('ready to merge', 'anyone'), color('merged')], ['red', 'plain', 'yellow', 'blue', 'green', 'plain']);
  assert.equal(tail('fix/12/2-save'), '12/2-save');
  assert.equal(aheadWords({ ahead: 1, behind: 3 }, 'dev'), '1 commit ahead of dev, 3 behind.');
  assert.match(aheadWords({ ahead: 0, behind: 0 }, 'dev'), /no work on it yet/);
});
