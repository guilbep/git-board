import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import type { SendingWords } from './api/types.ts';
import { askedOf, receiving } from './sending.ts';

const words = (o: Partial<SendingWords> = {}): SendingWords => ({ places: [], left: [], question: 'Send?', ...o });
const forge = { where: 'gh · GitHub · o/r', readers: 'public, everyone can read it', says: ['1 issue changed'], writes: ['"A": title "a" → "b"'], more: 0 };

test('what is asked: the places, the git push last, the parts chosen', () => {
  const git = { where: 'Then git push to origin', readers: 'private', says: ['1 issue'], writes: [], more: 0 };
  const a = askedOf({ only: ['send'], sending: { words: words({ places: [forge], git, left: ["'gl' can't be read, so nothing goes there (403)"] }) } });
  assert.deepEqual(a.places, [forge, git]);
  assert.deepEqual(a.left, ["'gl' can't be read, so nothing goes there (403)"]);
  assert.equal(a.only, 'Only: send. The other parts are left for the next sync.');
  assert.equal(a.unknown, '');
  assert.equal(a.details, true);
  assert.match(a.since, /git push sends the whole board/);
  assert.equal(askedOf({ sending: { words: words({ places: [forge] }) } }).since, 'Only this is sent. A change made since waits for the next sync.');
});

test('a board that can not be listed asks its whole question, with no details', () => {
  const question = "git-board can't list what this sends: this board is kept in PostgreSQL. Send anyway?";
  const { since: _, ...a } = askedOf({ sending: { unknown: 'this board is kept in PostgreSQL', words: words({ question }) } });
  assert.deepEqual(a, { unknown: question, places: [], left: [], only: '', details: false });
});

// the words are the command line's: those that name a flag or a command
// are the page's here, and still the server's there
test('no word names a command', () => {
  const held = '3 issues to create wait for --allow-create';
  const note = 'git board project push --check lists its values';
  const a = askedOf({ sending: { words: words({ places: [{ ...forge, says: [held] }, { where: 'The GitHub Project o/1', readers: '', says: ['2 values changed'], writes: [], more: 0, note }] }) } });
  assert.deepEqual(a.places[0]!.says, ['3 issues to create wait until the box that creates issues is ticked, in Settings › Sync']);
  assert.equal(a.places[1]!.note, 'Check, in Settings › Sync, lists its values');
  const server = readFileSync(new URL('../../app/sendingwords.go', import.meta.url), 'utf8');
  assert.ok(server.includes('" to create wait for --allow-create"') && server.includes(`"${note}"`), 'app/sendingwords.go says it otherwise: change forPage too');
});

test('only receiving: the same run, its way pull, and the parts that receive', () => {
  assert.deepEqual(receiving({ scope: 'all', remote: 'origin', allow_create: true }), { scope: 'all', remote: 'origin', way: 'pull' });
  assert.deepEqual(receiving({ scope: 'forges', way: 'push', issue: 'a1' }), { scope: 'forges', way: 'pull', issue: 'a1' });
  assert.deepEqual(receiving({ scope: 'all', only: ['pull-new', 'send'] }), { scope: 'all', way: 'pull', only: ['pull-new'] });
  assert.equal(receiving({ scope: 'all', only: ['create', 'send'] }), null);
});
