// Run with: node --test src/logins.test.ts
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { blockWords, blockingLogin, pillWords, shouldRecheck } from './logins.ts';
import type { BadLogin } from './api/types.ts';

const refused: BadLogin = { forge: 'gh', kind: 'github', host: 'github.com', state: 'refused', device: true };
const missing: BadLogin = { forge: 'gl', kind: 'gitlab', host: 'gitlab.com', state: 'missing' };

test('a good or unknown login shows no pill', () => {
  assert.equal(pillWords(undefined), '');
  assert.equal(pillWords([]), '');
  assert.equal(pillWords([refused, missing]), 'GitHub: log in');
});

test('the run looks at the forges it needs', () => {
  assert.equal(blockingLogin(undefined), null);
  assert.equal(blockingLogin([refused, missing]), refused);
  assert.equal(blockingLogin([refused, missing], ['gl']), missing);
  assert.equal(blockingLogin([refused], ['other']), null);
  assert.equal(blockWords(refused), 'GitHub refused your token');
  assert.equal(blockWords(missing), 'No token for GitLab');
});

test('the focus asks again after a minute, not on open', () => {
  assert.equal(shouldRecheck(0, 0, 1_000), false);
  assert.equal(shouldRecheck(0, 0, 60_000), true);
  assert.equal(shouldRecheck(0, 70_000, 100_000), false);
  assert.equal(shouldRecheck(0, 70_000, 130_000), true);
});
