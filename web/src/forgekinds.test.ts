import assert from 'node:assert/strict';
import { test } from 'node:test';
import { kindName, kindOf } from './forgekinds.ts';

test('a host says its kind, as forge/kinds.go reads it', () => {
  for (const [host, kind] of [['github.com', 'github'], ['gitlab.epfl.ch', 'gitlab'], ['codeberg.org', 'forgejo'], ['forgejo.lab.ch', 'forgejo'], ['gitea.lab.ch', 'forgejo'], ['git.lab.ch', '']]) {
    assert.equal(kindOf(host!), kind, host);
  }
  assert.equal(kindName('forgejo'), 'Forgejo');
  assert.equal(kindName('bitbucket'), 'bitbucket');
});
