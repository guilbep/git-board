// GitHub gives a login only to who knows the application's secret, and a page
// can't keep one. This passes a login on, keeps nothing and logs nothing.
import { GITHUB_APP } from '../apps.ts';
import { app, say, type Ask, type Env } from './env.ts';

const passed = ['grant_type', 'code', 'redirect_uri', 'code_verifier', 'refresh_token'];

const pause = (ms: number) => new Promise((r) => setTimeout(r, ms));
export async function answer(q: Request, env: Env, ask: Ask, wait = pause): Promise<Response> {
  const url = new URL(q.url);
  const what = /^\/login\/github\/(token|revoke)$/.exec(url.pathname)?.[1];
  if (!what) return new Response('Not found', { status: 404 });
  // a browser says itself which page asks: only this address
  if (q.method !== 'POST' || q.headers.get('Origin') !== url.origin) return say({ error: 'forbidden' }, 403);
  if (!env.GITHUB_SECRET) return say({ error: 'not_set_up' }, 503);
  const text = await q.text();
  if (text.length > 4096) return say({ error: 'too_long' }, 413);
  const had = new URLSearchParams(text);
  try {
    if (what === 'revoke') {
      const r = await ask(`https://api.github.com/applications/${GITHUB_APP}/token`, {
        method: 'DELETE',
        headers: app(env),
        body: JSON.stringify({ access_token: had.get('token') ?? '' }),
      });
      return say({}, r.ok || r.status === 404 || r.status === 422 ? 200 : 502); // it ended before: fine
    }
    const body = new URLSearchParams({ client_id: GITHUB_APP, client_secret: env.GITHUB_SECRET });
    for (const k of passed) if (had.has(k)) body.set(k, had.get(k)!);
    const login = () => ask('https://github.com/login/oauth/access_token', { method: 'POST', headers: { Accept: 'application/json', 'User-Agent': 'git-board-pocket' }, body });
    let r = await login();
    // now and then GitHub says "too many requests" to Cloudflare's addresses,
    // which many share. That uses up no code, so it is asked again; no other
    // failure is, as the code may be gone
    for (const ms of [500, 1500, 3000, 6000]) {
      if (r.status !== 429) break;
      await wait(ms);
      r = await login();
    }
    if (r.status === 429) return say({ error: 'busy', after: Number(r.headers.get('Retry-After')) || undefined }, 429);
    if (!r.ok) return say({ error: 'no_answer' }, 502);
    // GitHub says no with a 200
    const a = (await r.json()) as { error?: string; access_token?: string; refresh_token?: string; expires_in?: number };
    if (a.error === 'bad_verification_code' || a.error === 'bad_refresh_token') return say({ error: a.error }, 400);
    if (!a.access_token) return say({ error: a.error ?? 'no_answer' }, 502); // a wrong secret, say: not the person's fault
    return say({ access_token: a.access_token, refresh_token: a.refresh_token, expires_in: a.expires_in });
  } catch {
    return say({ error: 'no_answer' }, 502);
  }
}
