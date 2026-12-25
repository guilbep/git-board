// Run with: node --test src/api/error.test.ts
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { ApiError, errorOf, isStale } from './error.ts';

test('the one error shape: its code, message and field', () => {
  assert.deepEqual(errorOf('{"code":"stale","message":"the issue changed since you read it","field":"title"}'), {
    code: 'stale', message: 'the issue changed since you read it', field: 'title',
  });
  assert.deepEqual(errorOf('{"code":"not-found","message":"no such issue"}'), { code: 'not-found', message: 'no such issue', field: '' });
});

test('a body not the shape is shown as it is', () => {
  assert.deepEqual(errorOf('Bad Gateway'), { code: '', message: 'Bad Gateway', field: '' });
  assert.deepEqual(errorOf(''), { code: '', message: '', field: '' });
  assert.deepEqual(errorOf('null'), { code: '', message: 'null', field: '' });
  assert.deepEqual(errorOf('{"ok":false}'), { code: '', message: '{"ok":false}', field: '' });
});

test('stale is a 412', () => {
  assert.equal(isStale(new ApiError('changed', 412, 'stale')), true);
  assert.equal(isStale(new ApiError('gone', 404, 'not-found')), false);
  assert.equal(isStale(new Error('x')), false);
});

test('a server error that ends on a command says the page\'s way instead (GB-59)', async () => {
  const { forPage, message } = await import('./error.ts');
  const said: [string, string][] = [
    ["origin has changes this repository doesn't have: git board pull first", "origin has changes this repository doesn't have: pull first, in Sync"],
    ['@me is the person you write as: choose one (git board me --new, Settings › You), or pass --me / set GIT_BOARD_ME', '@me is the person you write as: choose one in Settings › You'],
    ['cannot undo: your last change here created the issue; git board delete 1a2b3c4d deletes it', 'cannot undo: your last change here created the issue; Delete, in its menu, deletes it'],
    ['v1.0.0, cut offline, isn\'t pushed yet: a deploy, or git-board release cut, pushes it first', "v1.0.0, cut offline, isn't pushed yet: a deploy pushes it first"],
    ['Ann <a@x> is already a person, as 1a2b3c4d: git board me 1a2b3c4d', 'Ann <a@x> is already a person, as 1a2b3c4d'],
    ['nothing of a command here', 'nothing of a command here'],
    // the reset guard, alone and in a check's joined steps
    ["origin's board was started over on 2026-12-05 15:04: git board reset --hard origin takes it",
      "origin's board was started over on 2026-12-05 15:04: Take origin's board, in Settings › Sync › Start over, takes it"],
    ["pull: this clone's board was started over on 2026-12-05 15:04, origin's wasn't: git board push --prune makes origin match, git board reset --hard origin goes back to it\nforges: no token",
      "pull: this clone's board was started over on 2026-12-05 15:04, origin's wasn't: Give origin this board, in Settings › Sync › Start over, makes origin match. Take origin's board goes back to it\nforges: no token"],
    ["no start-over here to push: this clone's board didn't start over; git board reset --hard first",
      "no start-over here to push: this clone's board didn't start over: Empty this clone's board, in Settings › Sync › Start over, first"],
  ];
  for (const [server, page] of said) assert.equal(forPage(server), page);
  assert.equal(message(new Error('x: git board pull first')), 'x: pull first, in Sync');
});

test('what an import of a scan leaves out points to the page\'s box', async () => {
  const { allLabel, forPage } = await import('./error.ts');
  assert.equal(
    forPage('Left out: 9 on lines this issue did not change (--all takes them), 1 not in this repository (--all takes it).'),
    `Left out: 9 on lines this issue did not change (“${allLabel}” takes them), 1 not in this repository (“${allLabel}” takes it).`,
  );
  assert.doesNotMatch(forPage("the scan names a commit that is not on the issue's branch: say which one was scanned with --commit"), /--commit/);
});

test('a refusal or a note that names publish-private points to the page\'s box', async () => {
  const { forPage } = await import('./error.ts');
  const box = '“Publish what came from a project that isn\'t public”, in Settings › Sync';
  assert.equal(
    forPage('1 issue keeps something off this project: it came from a project that isn\'t public. publish-private under [forges] in the configuration sends it'),
    `1 issue keeps something off this project: it came from a project that isn't public. Tick ${box}, to send it`,
  );
  assert.equal(
    forPage('pushing the board to origin: github.com/o/r is public, and the board holds what gitlab, which isn\'t public, synced; nothing private is published: set publish-private under [forges] in .git-board.toml to push it anyway'),
    `pushing the board to origin: github.com/o/r is public, and the board holds what gitlab, which isn't public, synced; nothing private is published: tick ${box}, to push it anyway`,
  );
  assert.equal(
    forPage("pushing the board to origin: github.com/o/r's visibility can't be read (403), and the board holds what forges synced: set publish-private under [forges] in .git-board.toml to push it anyway"),
    `pushing the board to origin: github.com/o/r's visibility can't be read (403), and the board holds what forges synced: tick ${box}, to push it anyway`,
  );
  // a refused or missing token: the Tokens table, never the box (app/remote.go)
  const refused = "pushing the board to origin: github.com/o/r's visibility can't be read (github: GET https://api.github.com/repos/o/r: 401 Bad credentials: github: bad credentials): github.com refused the token, or none was found: Settings › Sync › Tokens says which token is used";
  assert.equal(forPage(refused), refused);
  assert.ok(!forPage(refused).includes('Publish what came'));
  // a whole sync joins its steps' errors: the refusal is not always last
  assert.equal(
    forPage('push: x is public, and the board holds what y synced: set publish-private under [forges] in .git-board.toml to push it anyway\nforges: no token'),
    `push: x is public, and the board holds what y synced: tick ${box}, to push it anyway\nforges: no token`,
  );
});
