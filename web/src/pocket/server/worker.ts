// The part of Pocket that runs on a server, Cloudflare's: GitHub's login, and
// the notifications. No issue is kept here, and no login. Its two secrets are
// in Cloudflare's settings alone.
import type { Ask, Env } from './env.ts';
import { answer } from './login.ts';
import { hook, notify } from './notify.ts';

export { Person } from './person.ts';

export async function serve(q: Request, env: Env, ask: Ask): Promise<Response> {
  const { pathname } = new URL(q.url);
  if (pathname === '/hook/github') return hook(q, env);
  if (pathname.startsWith('/notify/')) return notify(q, env, ask);
  return answer(q, env, ask);
}
export default { fetch: (q: Request, env: Env) => serve(q, env, (u, i) => fetch(u, i)) };
