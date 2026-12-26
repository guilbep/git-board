// Run with: node --test web/src/richtext.test.ts
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { linkOfIssue, refLinks, refTokens } from './richtext.ts';

test('#refs and @mentions become tokens, the rest stays text', () => {
  assert.deepEqual(refTokens('see #12 and @alice-b, not a#3 or me@example.com'), [
    { text: 'see ' },
    { ref: '12', text: '#12' },
    { text: ' and ' },
    { mention: 'alice-b', text: '@alice-b' },
    { text: ', not a#3 or me@example.com' },
  ]);
});

test('text without refs is one token', () => {
  assert.deepEqual(refTokens('plain text'), [{ text: 'plain text' }]);
});

test('a mention does not end with punctuation', () => {
  assert.deepEqual(refTokens('thanks @bob.'), [{ text: 'thanks ' }, { mention: 'bob', text: '@bob' }, { text: '.' }]);
});

// enhance's links, without a DOM: refLinks decides each token (#89)
const base = {
  refHref: (n: string) => `https://github.com/o/r/issues/${n}`,
  mentionHref: (login: string) => `https://github.com/${login}`,
  addressHref: (a: string) => `http://localhost/#/open?name=${encodeURIComponent(a)}`,
};

test('refLinks: #n stays in the page, @name opens the forge in a new tab', () => {
  assert.deepEqual(refLinks('see #12, @ann', base), [
    { text: 'see ' },
    { text: '#12', href: 'https://github.com/o/r/issues/12', className: 'issue-ref', ref: '12' },
    { text: ', ' },
    { text: '@ann', href: 'https://github.com/ann', className: 'mention', target: '_blank', rel: 'noopener noreferrer' },
  ]);
});

test('refLinks: no ref and no mention leaves the node as it is', () => {
  assert.equal(refLinks('a plain line, a@b.c', base), null);
});

test('refLinks: an href that is not http(s), or none, keeps the token as text', () => {
  const evil = { refHref: () => 'javascript:alert(1)', mentionHref: () => 'data:text/html,x', addressHref: () => 'javascript:alert(1)' };
  assert.deepEqual(refLinks('#3 @bob x.ch/a/b#1', evil), [{ text: '#3' }, { text: ' ' }, { text: '@bob' }, { text: ' ' }, { text: 'x.ch/a/b#1' }]);
  assert.deepEqual(refLinks('#3', { refHref: () => undefined, mentionHref: () => undefined, addressHref: () => undefined }), [{ text: '#3' }]);
});

// the same forms as domain/issues/address_test.go's TestAddressesIn
test('a full address is a link, a URL or a path that looks like one is not', () => {
  const found = (t: string) => refTokens(t).flatMap((x) => (x.address ? [x.address] : []));
  assert.deepEqual(found('see gitlab.epfl.ch/a/b#12, (gitlab.lab.ch:8443/a/c#GB-1) and x.ch/a/d#1f3c222.'), ['gitlab.epfl.ch/a/b#12', 'gitlab.lab.ch:8443/a/c#GB-1', 'x.ch/a/d#1f3c222']);
  for (const t of ['https://x.ch/a/b#3', 'a/b#3', 'x.ch#3', 'x.ch/a/../b#3', 'x.ch/a/b#12-a', `x.ch/${'a'.repeat(500)}#1`]) assert.deepEqual(found(t), [], t);
  assert.deepEqual(refLinks('x.ch/a/b#1 #2', base)?.[0], { text: 'x.ch/a/b#1', href: 'http://localhost/#/open?name=x.ch%2Fa%2Fb%231', className: 'issue-address', address: 'x.ch/a/b#1' });
  const id = '1f3c'.repeat(10);
  assert.equal(linkOfIssue(`https://x.ch/a/b/issues/1#git-board-${id}`), true);
  assert.equal(linkOfIssue(`javascript:alert(1)//https://x.ch#git-board-${id}`), false);
});
