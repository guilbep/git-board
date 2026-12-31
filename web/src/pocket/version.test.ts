import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { cameIn, nexts, takesVersion } from './version.ts';

test('the next versions', () => {
  assert.deepEqual(nexts('v0.22.1').map((x) => x.version), ['0.22.2', '0.23.0', '1.0.0']);
  assert.deepEqual(nexts('').map((x) => x.version), ['0.1.0', '1.0.0']);
});
test('what came in: pull requests, else commits, the latest first', () => {
  assert.deepEqual(cameIn(['a small step', 'Merge pull request #7 from me/x\n\nPins', 'Icons (#8)\n\nmore']), ['Icons #8', 'Pins #7']);
  assert.deepEqual(cameIn(['one\n\ntext', 'two']), ['two', 'one']);
});
test('a workflow with a version to give, and no other', () => {
  assert.ok(takesVersion(readFileSync(new URL('../../../.github/workflows/release.yml', import.meta.url), 'utf8')));
  assert.ok(!takesVersion(readFileSync(new URL('../../../.github/workflows/mac.yml', import.meta.url), 'utf8')));
  assert.ok(!takesVersion('on:\n  push:\n  workflow_dispatch:\njobs:\n  a:\n    with:\n      version:\n'));
});
