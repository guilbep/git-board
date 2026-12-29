// Run with: node --test src/pocket/patch.test.ts
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { lines } from './patch.ts';

test('each line has its number, old or new', () => {
  const got = lines('@@ -10,3 +10,4 @@ func main() {\n same\n-old\n+new\n+more\n same too\n\\ No newline at end of file').map((l) => [l.is, l.n, l.text]);
  assert.deepEqual(got, [['jump', '', 'func main() {'], ['same', '10', 'same'], ['cut', '11', 'old'], ['add', '11', 'new'], ['add', '12', 'more'], ['same', '13', 'same too'], ['jump', '', 'No newline at end of file']]);
  assert.deepEqual(lines(''), []);
});
