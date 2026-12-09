import assert from 'node:assert/strict';
import { test } from 'node:test';
import { entryOf, isNewBuild } from './newbuild.ts';

const html = (src: string) => `<!doctype html><html><head><script src="theme.js"></script><script type="module" crossorigin src="${src}"></script></head></html>`;

test('entryOf reads the module script, not the plain one', () => {
  assert.equal(entryOf(html('/assets/index-abc.js')), '/assets/index-abc.js');
  assert.equal(entryOf('<html><script src="theme.js"></script></html>'), '');
});

test('isNewBuild: another entry script, and never on a page with none', () => {
  assert.equal(isNewBuild('/assets/index-abc.js', html('/assets/index-abc.js')), false);
  assert.equal(isNewBuild('/assets/index-abc.js', html('/assets/index-def.js')), true);
  assert.equal(isNewBuild('/assets/index-abc.js', '<html>502</html>'), false);
  assert.equal(isNewBuild('', html('/assets/index-def.js')), false);
});
