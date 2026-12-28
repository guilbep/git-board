// A GitLab that people log in at (forgelogin.spec.ts): its page asks who you
// are, with a button for each person, and its API says what each of them may
// do in the one project. With a group it is the forge of a Library too
// (hosted.spec.ts): it lists the group's projects to the server's token, and
// has their git over HTTP.
import { spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { createServer } from 'node:http';

// back is the board's address here: the one it told the forge is https.
// group is { dir, token, projects: [{ id, path, about, sees: [who] }] }, each a
// bare repository at <dir>/<path>.git.
export function fakeLogin(project, back, secret, group) {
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
    if (group && url.pathname.includes('.git/')) return backend(group.dir, url, req, res);
    if (group && Object.values(req.headers).some((h) => `${h}`.split(' ').pop() === group.token)) { // the server's own login
      if (url.pathname === '/api/v4/user') return json(res, 200, { id: 9, username: 'server', name: 'Server' });
      if (url.pathname !== '/api/v4/groups/lab/projects') return json(res, 404, {});
      return json(res, 200, group.projects.map((g) => ({ id: g.id, path_with_namespace: g.path, default_branch: 'main', description: g.about })));
    }
    const who = (req.headers.authorization ?? '').replace('Bearer ', '');
    const p = people[who];
    if (!p) return json(res, 401, {});
    if (url.pathname === '/api/v4/user') return json(res, 200, { id: p.id, username: who, name: p.name });
    const seen = group?.projects.find((g) => g.sees.includes(who) && `${url.pathname}/`.startsWith(`/api/v4/projects/${g.id}/`));
    const at = `/api/v4/projects/${encodeURIComponent(seen?.id ?? project)}`;
    if (p.none || !url.pathname.startsWith(at)) return json(res, 404, {});
    if (url.pathname === at) return json(res, 200, { permissions: { project_access: { access_level: p.level }, group_access: null } });
    if (url.pathname === `${at}/issues`) return json(res, 200, []);
    return json(res, p.code ? 200 : 403, []);
  });
}

// git's own HTTP server, a CGI program, for the repositories in dir
function backend(dir, url, req, res) {
  const p = spawn('git', ['http-backend'], {
    env: {
      ...process.env, GIT_PROJECT_ROOT: dir, GIT_HTTP_EXPORT_ALL: '1', REQUEST_METHOD: req.method, PATH_INFO: url.pathname, QUERY_STRING: url.search.slice(1),
      CONTENT_TYPE: req.headers['content-type'] ?? '', HTTP_CONTENT_ENCODING: req.headers['content-encoding'] ?? '', GIT_PROTOCOL: req.headers['git-protocol'] ?? '',
      ...(req.headers['content-length'] && { CONTENT_LENGTH: req.headers['content-length'] }),
    },
    stdio: ['pipe', 'pipe', 'ignore'],
  });
  p.stdin.on('error', () => {});
  req.pipe(p.stdin);
  const parts = [];
  p.stdout.on('data', (c) => parts.push(c));
  p.on('close', () => {
    const all = Buffer.concat(parts);
    const end = all.indexOf('\r\n\r\n');
    const headers = Object.fromEntries(all.subarray(0, end).toString().split('\r\n').map((l) => l.split(/: (.*)/s).slice(0, 2)));
    const status = Number.parseInt(headers.Status ?? '200', 10);
    delete headers.Status;
    res.writeHead(status, headers).end(all.subarray(end + 4));
  });
}
