// The notifications: a page turns them on for its phone, and GitHub sends what
// happens, signed (docs/guide/pocket.md).
import { GITHUB_APP } from '../apps.ts';
import { KEYS, app, say, tell, type Ask, type Env } from './env.ts';
import { news, type Event } from './news.ts';
import type { On, Told } from './person.ts';
import { carried, type Keys, type Phone } from './push.ts';

export async function notify(q: Request, env: Env, ask: Ask): Promise<Response> {
  const url = new URL(q.url);
  if (q.method !== 'POST' || q.headers.get('Origin') !== url.origin) return say({ error: 'forbidden' }, 403);
  if (!env.GITHUB_SECRET || !env.GITHUB_HOOK_SECRET || !env.PEOPLE) return say({ error: 'not_set_up' }, 503);
  const text = await q.text();
  if (text.length > 8192) return say({ error: 'too_long' }, 413);
  if (url.pathname === '/notify/key') {
    const keys = (await (await tell(env, KEYS, 'keys', {})).json()) as Keys;
    return say({ key: keys.open }); // the other half stays here
  }
  let b: { token?: string; login?: string; phone?: Phone };
  try {
    b = JSON.parse(text);
  } catch {
    return say({ error: 'bad' }, 400);
  }
  const phone = b.phone;
  if (!phone || typeof phone.endpoint !== 'string' || !carried(phone.endpoint)) return say({ error: 'bad_phone' }, 400);
  // who knows a phone's address is that phone: no login is needed to end it
  if (url.pathname === '/notify/off') return say(await (await tell(env, String(b.login ?? '').toLowerCase(), 'off', { endpoint: phone.endpoint })).json());
  if (url.pathname !== '/notify/on') return say({ error: 'not_found' }, 404);

  // GitHub says whose login this is, and that it is one of this application's:
  // one of another application must not open a person's news
  const who = await ask(`https://api.github.com/applications/${GITHUB_APP}/token`, { method: 'POST', headers: app(env), body: JSON.stringify({ access_token: String(b.token ?? '') }) });
  if (who.status === 404 || who.status === 422) return say({ error: 'bad_login' }, 401);
  if (!who.ok) return say({ error: 'no_answer' }, 502);
  const { user } = (await who.json()) as { user: { id: number; login: string } | null };
  if (!user) return say({ error: 'bad_login' }, 401);
  const repos = await readable(ask, String(b.token));
  if (!repos) return say({ error: 'no_answer' }, 502);
  const on: On = { id: user.id, repos, phone: { endpoint: phone.endpoint, p256dh: String(phone.p256dh), auth: String(phone.auth) }, from: url.origin };
  return say(await (await tell(env, user.login.toLowerCase(), 'on', on)).json());
}

// readable is the repositories that this person may read, asked with their own
// login: what the page says itself would be no proof.
// ponytail: 40 questions at most, 4,000 repositories: Cloudflare's free plan
// allows 50 for each request
async function readable(ask: Ask, token: string): Promise<number[] | undefined> {
  const get = (path: string) => ask(`https://api.github.com${path}`, { headers: { Authorization: `Bearer ${token}`, Accept: 'application/vnd.github+json', 'User-Agent': 'git-board-pocket' } });
  const first = await get('/user/installations?per_page=100');
  if (!first.ok) return undefined;
  const { installations } = (await first.json()) as { installations: { id: number; suspended_at?: string | null }[] };
  const out: number[] = [];
  let left = 40;
  for (const i of installations.filter((x) => !x.suspended_at)) {
    for (let page = 1; left > 0; page++) {
      left--;
      const r = await get(`/user/installations/${i.id}/repositories?per_page=100&page=${page}`);
      if (r.status === 403 || r.status === 404) break; // this one is not theirs any more
      if (!r.ok) return undefined;
      const { repositories } = (await r.json()) as { repositories: { id: number }[] };
      out.push(...repositories.map((x) => x.id));
      if (repositories.length < 100) break;
    }
  }
  return out;
}

const hex = (s: string) => Uint8Array.from(s.match(/../g) ?? [], (x) => parseInt(x, 16));
export async function hook(q: Request, env: Env): Promise<Response> {
  if (q.method !== 'POST') return say({ error: 'not_found' }, 404);
  if (!env.GITHUB_HOOK_SECRET || !env.PEOPLE) return say({ error: 'not_set_up' }, 503);
  if (Number(q.headers.get('Content-Length') ?? 0) > 2_000_000) return say({ error: 'too_long' }, 413);
  const body = await q.arrayBuffer();
  const key = await crypto.subtle.importKey('raw', new TextEncoder().encode(env.GITHUB_HOOK_SECRET), { name: 'HMAC', hash: 'SHA-256' }, false, ['verify']);
  const said = /^sha256=([0-9a-f]{64})$/.exec(q.headers.get('X-Hub-Signature-256') ?? '')?.[1];
  if (!said || !(await crypto.subtle.verify('HMAC', key, hex(said), body))) return say({ error: 'forbidden' }, 403);
  let e: Event;
  try {
    e = JSON.parse(new TextDecoder().decode(body));
  } catch {
    return say({ error: 'bad' }, 400); // GitHub's content type is a form: json is asked for
  }
  const all = news(q.headers.get('X-GitHub-Event') ?? '', e);
  const from = new URL(q.url).origin;
  const told = await Promise.all(all.map(async (n) => {
    const w: Told = { id: n.id, repo: e.repository!.id, note: n.note, from };
    return ((await (await tell(env, n.to, 'tell', w)).json()) as { told: number }).told;
  }));
  return say({ told: told.reduce((a, b) => a + b, 0) });
}
