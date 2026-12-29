// Run with: node --test src/pocket/server/login.test.ts
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { answer } from './login.ts';

const HERE = 'https://pocket.example';
const post = (path: string, body: Record<string, string>, origin: string | null = HERE) => new Request(HERE + path, { method: 'POST', body: new URLSearchParams(body), headers: origin ? { Origin: origin } : {} });
const env = { GITHUB_SECRET: 'hush' };
const never = () => assert.fail('GitHub was asked');

test('it passes a login on, with the secret, and gives back no more than the login', async () => {
  let sent = '';
  const r = await answer(post('/login/github/token', { grant_type: 'refresh_token', refresh_token: 'r1', client_id: 'other', client_secret: 'other', scope: 'all' }), env, async (u, i) => {
    sent = `${u} ${String(i.body)}`;
    return Response.json({ access_token: 'a2', refresh_token: 'r2', expires_in: 28800, more: 'x' });
  });
  assert.equal(sent, 'https://github.com/login/oauth/access_token client_id=Iv23liaEmgq7ovhrcXkC&client_secret=hush&grant_type=refresh_token&refresh_token=r1');
  assert.deepEqual(await r.json(), { access_token: 'a2', refresh_token: 'r2', expires_in: 28800 });
  assert.equal(r.headers.get('Cache-Control'), 'no-store');
});

test('it answers this page alone, and nothing else than a login', async () => {
  for (const origin of ['https://evil.example', null]) assert.equal((await answer(post('/login/github/token', {}, origin), env, never)).status, 403);
  assert.equal((await answer(new Request(`${HERE}/login/github/token`, { headers: { Origin: HERE } }), env, never)).status, 403);
  assert.equal((await answer(post('/login/github/user', {}), env, never)).status, 404);
  assert.equal((await answer(post('/login/github/token', { code: 'x'.repeat(5000) }), env, never)).status, 413);
  assert.equal((await answer(post('/login/github/token', {}), {}, never)).status, 503);
});

test('a login that ended is told from a fault that passes', async () => {
  const ask = async (said: () => Response) => (await answer(post('/login/github/token', { code: 'x' }), env, async () => said())).status;
  assert.equal(await ask(() => Response.json({ error: 'bad_refresh_token' })), 400);
  assert.equal(await ask(() => Response.json({ error: 'incorrect_client_credentials' })), 502);
  assert.equal(await ask(() => new Response('', { status: 503 })), 502);
  assert.equal(await ask(() => { throw new Error('no network'); }), 502);
});

test('"too many requests" is asked again, some times, and nothing else is', async () => {
  const go = async (said: number[]) => {
    let n = 0;
    const r = await answer(post('/login/github/token', { code: 'x' }), env, async () => {
      const status = said[Math.min(n++, said.length - 1)]!;
      return status === 200 ? Response.json({ access_token: 'a' }) : new Response('', { status });
    }, async () => {});
    return [n, r.status];
  };
  assert.deepEqual(await go([429, 429, 200]), [3, 200]);
  assert.deepEqual(await go([429]), [5, 429]);
  assert.deepEqual(await go([503, 200]), [1, 502]);
  const busy = await answer(post('/login/github/token', { code: 'x' }), env, async () => new Response('', { status: 429, headers: { 'Retry-After': '90' } }), async () => {});
  assert.deepEqual(await busy.json(), { error: 'busy', after: 90 });
});
