import assert from 'node:assert/strict';
import test from 'node:test';
import { mark, marksIn } from './marks.ts';

test('the boxes of a text, not those in its code or its comments', () => {
  const body = '# To do\r\n- [ ] one\r\n  * [x] two\r\n1. [X] three\r\n<!-- - [ ] hidden\n- [ ] too -->\n```\n- [ ] code\n```\n> - [ ] quoted\n- [ ]\n- [link](x)\ntext - [ ] no\n';
  const m = marksIn(body);
  assert.deepEqual(m.map((x) => x.on), [false, true, true, false]);
  assert.equal(mark(body, m[0]!.at, true), body.replace('- [ ] one', '- [x] one'));
  assert.equal(mark(body, m[2]!.at, false), body.replace('[X] three', '[ ] three'));
  assert.equal(mark(body, m[3]!.at, true), body.replace('[ ] quoted', '[x] quoted'));
});
