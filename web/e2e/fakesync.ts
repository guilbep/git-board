// A server whose sync asks before it sends, answered by the test: POST
// /api/sync looks and ends in asks, a confirm sends once, a pull receives.
// What the server itself does is surface/http's sending_test.go; one test
// of sendask.spec.ts goes through the real one.
import type { Page } from '@playwright/test';

type Json = Record<string, unknown>;

// summary is what app.Sending says of two forges, the Project and origin
export function summary(id = 'SUMMARY1'): Json {
  return {
    id,
    words: {
      places: [
        {
          where: 'gh · GitHub · guilbep/git-board', readers: 'public, everyone can read it', more: 0,
          says: ['1 issue created, 1 issue changed, 1 comment posted'],
          writes: ['"Export the board as CSV": create it, with the text "The people who plan want the list in a spreadsheet."', '"Login fails after a restart": status "open" → "closed"', '"Login fails after a restart": comment "Fixed: the session file is read again when the server starts."'],
        },
        { where: 'backup · GitLab · team/board', readers: 'private', more: 0, says: ['1 issue changed'], writes: ['"Login fails after a restart": status "open" → "closed"'] },
        { where: 'The GitHub Project guilbep/4', readers: '', more: 0, says: ['2 values changed'], writes: [], note: 'git board project push --check lists its values' },
      ],
      left: ['"old" can\'t be read, so nothing goes there (github: 404 Not Found)'],
      git: { where: 'Then git push to origin', readers: 'public, everyone can read it', more: 0, says: ['2 issues, with their comments and any change made since'], writes: [] },
      question: 'Send?',
    },
  };
}

export interface Fake {
  posts: Json[]; // every POST's body
  stops: number;
  sending: Json | null; // what the next look finds, null for nothing to send
  refuse: { code: string; message: string } | null; // the next confirm's answer
  unsent: string[]; // what a run that ends says it left
  hold: boolean; // a look goes on until a Stop
  run: Json | null; // as GET /api/sync says it
}

export async function fakeSync(page: Page, o: Partial<Fake> = {}): Promise<Fake> {
  const s: Fake = { posts: [], stops: 0, sending: null, refuse: null, unsent: [], hold: false, run: null, ...o };
  let ids = 900;
  let asked: Json = {};
  await page.route('**/api/sync', async (r) => {
    const m = r.request().method();
    if (m === 'DELETE') {
      s.stops++;
      s.run = { ...s.run, state: 'stopped', ended_at: new Date().toISOString() };
      return r.fulfill({ status: 202, body: '' });
    }
    if (m === 'GET') {
      // no bad login, whatever the server knows of this machine's: Sync would
      // ask for one instead (the nightly, on a runner with a network and no token)
      const res = await r.fetch();
      return r.fulfill({ response: res, json: { ...(await res.json()), logins: undefined, run: s.run } });
    }
    const body = r.request().postDataJSON() as Json;
    s.posts.push(body);
    if (body.confirm && s.refuse) {
      const refuse = s.refuse;
      s.refuse = null;
      return r.fulfill({ status: 409, json: refuse });
    }
    if (!body.confirm) asked = body; // a confirm runs what its summary was made for
    const of = asked;
    const run: Json = { id: String(++ids), scope: of.scope ?? 'forges', way: of.way ?? 'sync', dry_run: false, only: of.only ?? [], started_at: new Date().toISOString(), steps: [], tallies: [], parts: {}, ...(of.issue ? { issue: of.issue } : {}) };
    const looks = !body.confirm && body.way !== 'pull';
    const at = new Date().toISOString();
    if (looks && s.hold) s.run = { ...run, state: 'running', checking: true };
    else if (looks && s.sending) s.run = { ...run, state: 'asks', checking: true, sending: s.sending, ended_at: at };
    else s.run = { ...run, state: 'done', ended_at: at, unsent: s.unsent, report: { created: 0, updated: 0, unchanged: 0, posted: 0, pushed: body.confirm ? 1 : 0 } };
    return r.fulfill({ status: 202, json: { ...run, state: 'running', ...(looks ? { checking: true } : {}) } });
  });
  return s;
}
