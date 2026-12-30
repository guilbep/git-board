import assert from 'node:assert/strict';
import { test } from 'node:test';
import { homeOf, withHome } from './homelink.ts';

test('the way back is a home of this computer, and nothing else', () => {
  const home = 'http://localhost:8080/home/#/worktrees';
  assert.equal(homeOf(home), home);
  for (const bad of [null, '', 'home', 'javascript:alert(1)', 'https://localhost/home/', 'http://example.org/home/', 'http://localhost@example.org/home/', 'http://localhost:8080/', 'http://localhost:8080/home/?x=1'])
    assert.equal(homeOf(bad), '', String(bad));
  assert.equal(homeOf(new URL(withHome('http://localhost:8081/#/issues/ab', home)).searchParams.get('home')), home);
  assert.ok(withHome('http://localhost:8081/#/issues/ab', home).endsWith('#/issues/ab'));
});
