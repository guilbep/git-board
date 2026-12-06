// Run with: node --test src/configparse.test.ts
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { modelOf } from './configparse.ts';

test('[forges] publish-private: off by default, and a key, not a forge', () => {
  const at = (text: string) => modelOf({ text, version: 'v', exists: true });
  assert.equal(at('').publish_private, false);
  assert.equal(at('[forges]\npublish-private = false\n').publish_private, false);
  const m = at('[forges]\npublish-private = true\ndiscover = false\n\n[forges.gh]\nkind = "github"\nproject = "o/r"\n');
  assert.equal(m.publish_private, true);
  assert.deepEqual(m.forges.map((f) => f.name), ['gh']);
});
