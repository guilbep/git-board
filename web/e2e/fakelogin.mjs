// A GitLab that people log in at (forgelogin.spec.ts): its page asks who you
// are, with a button for each person, and its API says what each of them may
// do in the one project.
import { createHash } from 'node:crypto';
import { createServer } from 'node:http';

// back is the board's address here: the one it told the forge is https.
export function fakeLogin(project, back, secret) {
  const people = {
    dev: { id: 1, name: 'Dana Developer', code: true, level: 30 },
    guest: { id: 2, name: 'Gus Guest', code: false, level: 10 },
    lead: { id: 3, name: 'Lea Lead', code: false, level: 10 },
    stranger: { id: 4, name: 'Stan Stranger', none: true },
  };
  const codes = new Map(); // a code: who, and the challenge that it answers
  const json = (res, status, v) => res.writeHead(status, { 'Content-Type': 'application/json' }).end(JSON.stringify(v));
  return createServer(async (req, res) => {
    const url = new URL(req.url ?? '', 'http://x');
    const q = url.searchParams;
    if (url.pathname === '/oauth/authorize') {
      const links = Object.keys(people).map((who) => {
        const code = `${who}-${codes.size}`;
        codes.set(code, { who, challenge: q.get('code_challenge') });
        return `<p><a href="${back}/login/callback?code=${code}&state=${encodeURIComponent(q.get('state') ?? '')}">${who}</a></p>`;
      });
      return res.writeHead(200, { 'Content-Type': 'text/html' }).end(`<h1>Who are you</h1>${links.join('')}`);
    }
    if (url.pathname === '/oauth/token') {
      let body = '';
      for await (const part of req) body += part;
      const form = new URLSearchParams(body);
      const c = codes.get(form.get('code') ?? '');
      codes.delete(form.get('code') ?? '');
      const proven = c && createHash('sha256').update(form.get('code_verifier') ?? '').digest('base64url') === c.challenge;
      if (!proven || form.get('client_secret') !== secret) return json(res, 400, { error: 'invalid_grant' });
      return json(res, 200, { access_token: c.who, refresh_token: c.who, expires_in: 7200 });
    }
    const who = (req.headers.authorization ?? '').replace('Bearer ', '');
    const p = people[who];
    if (!p) return json(res, 401, {});
    if (url.pathname === '/api/v4/user') return json(res, 200, { id: p.id, username: who, name: p.name });
    const at = `/api/v4/projects/${encodeURIComponent(project)}`;
    if (p.none || !url.pathname.startsWith(at)) return json(res, 404, {});
    if (url.pathname === at) return json(res, 200, { permissions: { project_access: { access_level: p.level }, group_access: null } });
    if (url.pathname === `${at}/issues`) return json(res, 200, []);
    return json(res, p.code ? 200 : 403, []);
  });
}
