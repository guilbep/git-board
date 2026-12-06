// Run with: node --test src/configcheck.test.ts
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { checkOf } from './configcheck.ts';

test('a text that isn’t TOML: its line and column', () => {
  const c = checkOf('[fields.a]\nsingle = \n', '');
  assert.equal(c.ok, false);
  assert.equal(c.error?.line, 2);
});

test('TOML the server refused: its message', () => {
  assert.deepEqual(checkOf('[nope]\nx = 1\n', 'nope.x: git-board doesn’t know this key'), {
    ok: false, message: 'nope.x: git-board doesn’t know this key', warnings: [], summary: { fields: [], views: [], sprints: 0 },
  });
});

test('a good file: what it holds', () => {
  const c = checkOf('[fields.a]\n[fields.b]\n[views.x]\nfilter = ""\n[[sprints.list]]\nslug = "s"\n', '');
  assert.deepEqual(c.summary, { fields: ['a', 'b'], views: ['x'], sprints: 1 });
});

test('a sign-off key no validation status names: a warning, still valid', () => {
  const statuses = '[fields.status]\noptions = ["ready", "in-review", "qa", "done"]\n';
  const c = checkOf(`${statuses}[cycle.signoffs]\nqa = "qa-team"\nlegal = "lawyers"\n`, '');
  assert.equal(c.ok, true);
  assert.deepEqual(c.warnings, ['sign-off "legal" is named by no status: it counts as verify, and anyone can sign it off']);
  assert.deepEqual(checkOf(`${statuses}[cycle.signoffs]\nqa = "qa-team"\n`, '').warnings, []);
  assert.deepEqual(checkOf(`${statuses}[cycle]\nvalidation = ["legal"]\n[cycle.signoffs]\nlegal = "lawyers"\n`, '').warnings, []);
});
