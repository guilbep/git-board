// Run with: node --test src/pocket/server/notify.test.ts
import assert from 'node:assert/strict';
import { createHmac } from 'node:crypto';
import { test } from 'node:test';
import type { Env } from './env.ts';
import { named, news, type Event } from './news.ts';
import { Person } from './person.ts';
import { bytes, carried, seal, text } from './push.ts';
import { serve } from './worker.ts';

const HERE = 'https://pocket.example';

test('a message is sealed as RFC 8291 says, in its own example', async () => {
  const open = 'BP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A8';
  const b = bytes(open);
  const jwk = { kty: 'EC', crv: 'P-256', x: text(b.slice(1, 33)), y: text(b.slice(33)) };
  const kind = { name: 'ECDH', namedCurve: 'P-256' };
  const pair = { publicKey: await crypto.subtle.importKey('jwk', jwk, kind, true, []), privateKey: await crypto.subtle.importKey('jwk', { ...jwk, d: 'yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw' }, kind, true, ['deriveBits']) };
  const phone = { endpoint: '', p256dh: 'BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4', auth: 'BTBZMqHH6r4Tts7J_aSIgg' };
  assert.equal(text(await seal(phone, 'When I grow up, I want to be a watermelon', { pair, salt: bytes('DGv6ra1nlYgDCS1FRnbzlw') })),
    'DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN');
});

test('only the push servers of the browsers are sent to', () => {
  for (const ok of ['https://web.push.apple.com/x', 'https://fcm.googleapis.com/fcm/send/x', 'https://updates.push.services.mozilla.com/x']) assert.ok(carried(ok), ok);
  for (const no of ['http://web.push.apple.com/x', 'https://evil.example/push.apple.com', 'https://notpush.apple.com.evil.example/', 'https://web.push.apple.com:8080/', 'https://127.0.0.1/', 'x']) assert.ok(!carried(no), no);
});

const ada = { login: 'Ada', id: 1 };
const bob = { login: 'bob', id: 2 };
const repo = { id: 7, full_name: 'lab/maps' };
const issue = { number: 5, title: 'The legend overlaps', body: null, user: ada, assignees: [bob] };
const told = (kind: string, e: Partial<Event>) => news(kind, { sender: bob, repository: repo, ...e }).map((n) => `${n.to}: ${n.note.title}`);

test('each is told what waits for them, and not what they did', () => {
  assert.deepEqual(told('pull_request', { action: 'review_requested', pull_request: issue, requested_reviewer: ada }), ['ada: bob asks for your review']);
  assert.deepEqual(told('issues', { action: 'assigned', issue, assignee: ada }), ['ada: bob gives you an issue']);
  assert.deepEqual(told('issues', { action: 'assigned', issue, assignee: bob }), []);
  assert.deepEqual(told('issue_comment', { action: 'created', issue, comment: { body: 'look @Ada, and @carol' } }), ['ada: bob mentions you', 'carol: bob mentions you']);
  assert.deepEqual(told('issue_comment', { action: 'created', issue, comment: { body: 'done' }, sender: ada }), ['bob: Ada commented']);
  assert.deepEqual(told('issue_comment', { action: 'edited', issue, comment: { body: '@ada' } }), []);
  assert.deepEqual(told('pull_request_review', { action: 'submitted', pull_request: issue, review: { state: 'changes_requested', body: null } }), ['ada: bob asks for changes']);
  const suite = (conclusion: string) => told('check_suite', { action: 'completed', check_suite: { conclusion, head_branch: 'x', pull_requests: [{ number: 9 }] } });
  assert.deepEqual([suite('failure'), suite('success')], [['bob: Checks failed on #9'], []]);
  assert.deepEqual(named('mail a@b.ch, `@code`, @lab/team, ```\n@block\n``` (@dan) @eve.\n> @quoted'), ['dan', 'eve']);
});

// a Cloudflare of our own: one object for each name, its storage in memory
function cloud(ask: (url: string, init: RequestInit) => Promise<Response>) {
  const objects = new Map<string, Person>();
  const env: Env = { GITHUB_SECRET: 'hush', GITHUB_HOOK_SECRET: 'sign', PEOPLE: {
    idFromName: (n) => n,
    get: (n) => {
      const kept = new Map<string, unknown>();
      const p = objects.get(n as string) ?? new Person({ storage: { get: async <T>(k: string) => structuredClone(kept.get(k)) as T | undefined, put: async (k, v) => void kept.set(k, structuredClone(v)), deleteAll: async () => kept.clear() } }, env, ask);
      objects.set(n as string, p);
      return { fetch: (u, i) => p.fetch(new Request(u, i)) };
    },
  } };
  return env;
}
async function phone(endpoint: string) {
  const pair = (await crypto.subtle.generateKey({ name: 'ECDH', namedCurve: 'P-256' }, true, ['deriveBits'])) as CryptoKeyPair;
  return { endpoint, p256dh: text((await crypto.subtle.exportKey('raw', pair.publicKey)) as ArrayBuffer), auth: text(crypto.getRandomValues(new Uint8Array(16))) };
}

test('from a login to a phone: only repositories that GitHub says the person may read', async () => {
  const pushed: string[] = [];
  let answers = 201;
  const ask = async (url: string, init: RequestInit) => {
    const u = new URL(url);
    if (u.hostname === 'web.push.apple.com') {
      assert.match(new Headers(init.headers).get('Authorization')!, /^vapid t=[\w-]+\.[\w-]+\.[\w-]+, k=[\w-]+$/);
      pushed.push(u.pathname);
      return new Response(null, { status: answers });
    }
    if (u.pathname.startsWith('/applications/')) return (JSON.parse(String(init.body)) as { access_token: string }).access_token === 'good' ? Response.json({ user: ada }) : new Response('{}', { status: 404 });
    assert.equal(new Headers(init.headers).get('Authorization'), 'Bearer good');
    if (u.pathname === '/user/installations') return Response.json({ installations: [{ id: 1 }, { id: 2, suspended_at: 'x' }] });
    assert.equal(u.pathname, '/user/installations/1/repositories');
    return Response.json({ repositories: [{ id: 7 }] });
  };
  const env = cloud(ask);
  const page = async (path: string, body: unknown, origin = HERE) => {
    const r = await serve(new Request(HERE + path, { method: 'POST', body: JSON.stringify(body), headers: { Origin: origin } }), env, ask);
    return [r.status, await r.json()] as [number, Record<string, unknown>];
  };
  const hook = async (kind: string, e: unknown, secret = 'sign') => {
    const body = JSON.stringify(e);
    const r = await serve(new Request(`${HERE}/hook/github`, { method: 'POST', body, headers: { 'X-GitHub-Event': kind, 'X-Hub-Signature-256': `sha256=${createHmac('sha256', secret).update(body).digest('hex')}` } }), env, ask);
    return [r.status, ((await r.json()) as { told?: number }).told];
  };
  const asks = { action: 'review_requested', sender: bob, repository: repo, pull_request: issue, requested_reviewer: ada };

  assert.deepEqual(await hook('pull_request', asks), [200, 0]); // no phone yet
  const key = await page('/notify/key', {});
  assert.deepEqual(key, await page('/notify/key', {})); // the same one each time
  assert.deepEqual(Object.keys(key[1]), ['key']);
  const one = await phone('https://web.push.apple.com/one');
  assert.equal((await page('/notify/on', { token: 'bad', phone: one }))[0], 401);
  assert.equal((await page('/notify/on', { token: 'good', phone: one }, 'https://evil.example'))[0], 403);
  assert.equal((await page('/notify/on', { token: 'good', phone: { ...one, endpoint: 'https://evil.example/' } }))[0], 400);
  assert.deepEqual(await page('/notify/on', { token: 'good', phone: one }), [200, { on: true }]);
  await page('/notify/on', { token: 'good', phone: one }); // again, at the next opening: said once
  assert.deepEqual(pushed.splice(0), ['/one']);

  assert.deepEqual(await hook('pull_request', asks), [200, 1]);
  assert.deepEqual(await hook('pull_request', asks, 'other'), [403, undefined]);
  assert.deepEqual(await hook('pull_request', { ...asks, repository: { ...repo, id: 8 } }), [200, 0]); // not theirs to read
  assert.deepEqual(await hook('pull_request', { ...asks, requested_reviewer: { login: 'ada', id: 99 } }), [200, 0]); // another person with the login
  assert.deepEqual(pushed.splice(0), ['/one']);

  answers = 410; // the phone took the page off
  assert.deepEqual(await hook('pull_request', asks), [200, 0]);
  pushed.splice(0);
  answers = 201;
  assert.deepEqual(await hook('pull_request', asks), [200, 0]);
  assert.deepEqual(pushed, []);

  await page('/notify/on', { token: 'good', phone: one });
  assert.deepEqual(await page('/notify/off', { login: 'Ada', phone: one }), [200, { on: false }]);
  assert.deepEqual(await hook('pull_request', asks), [200, 0]);

  await page('/notify/on', { token: 'good', phone: one });
  const now = Date.now;
  Date.now = () => now() + 31 * 86_400_000; // not opened for a month
  assert.deepEqual(await hook('pull_request', asks), [200, 0]);
  Date.now = now;
});
