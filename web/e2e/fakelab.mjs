// A forge with organizations, for home (home.spec.ts): the part of GitHub's
// API that home asks, and the git repositories of a folder over HTTP. It
// answers reads alone, to its own token: home does nothing else.
import { execFileSync, spawn } from 'node:child_process';
import { createServer } from 'node:http';
import { join } from 'node:path';

// repos are [{ path, archived, fork }], each a bare repository at
// <dir>/<path>.git, but for the archived. issue is the title of its one issue
// on the forge, with a comment.
export function fakeLab(dir, repos, token) {
  const json = (res, status, v) => res.writeHead(status, { 'Content-Type': 'application/json' }).end(JSON.stringify(v));
  return createServer((req, res) => {
    const url = new URL(req.url ?? '', 'http://x');
    const [how, login] = (req.headers.authorization ?? '').split(' ');
    const given = how === 'Basic' ? Buffer.from(login ?? '', 'base64').toString().split(':')[1] : login;
    if (given !== token) return json(res.setHeader('WWW-Authenticate', 'Basic'), 401, { message: 'Bad credentials' });
    const git = /^\/(.+)\.git\/(info\/refs|git-upload-pack)$/.exec(url.pathname);
    if (git && repos.some((r) => r.path === git[1])) {
      const look = git[2] === 'info/refs';
      if (look ? url.searchParams.get('service') !== 'git-upload-pack' : req.method !== 'POST') return json(res, 403, { message: 'reads alone' });
      res.setHeader('Content-Type', `application/x-git-upload-pack-${look ? 'advertisement' : 'result'}`);
      if (look) res.write('001e# service=git-upload-pack\n0000');
      const p = spawn('git', ['upload-pack', '--stateless-rpc', ...(look ? ['--advertise-refs'] : []), join(dir, `${git[1]}.git`)], { env: { ...process.env, GIT_PROTOCOL: req.headers['git-protocol'] ?? '' } });
      req.pipe(p.stdin);
      p.stdin.on('error', () => {});
      return p.stdout.pipe(res);
    }
    if (req.method !== 'GET') return json(res, 403, { message: 'reads alone' });
    if (url.pathname === '/api/v3/user') return json(res, 200, { id: 1, login: 'ana' });
    if (url.pathname === '/api/v3/notifications') { // two reviews asked, one of them elsewhere
      return json(res, 200, [[repos[0].path, 'Fold it twice'], ['elsewhere/x', 'Not here']].map(([full_name, title], i) => ({
        id: `${i + 1}`, reason: 'review_requested', updated_at: '2026-01-02T12:00:00Z', subject: { type: 'PullRequest', title, url: `http://x/pulls/${i + 7}` }, repository: { full_name },
      })));
    }
    const org = /^\/api\/v3\/orgs\/([^/]+)\/repos$/.exec(url.pathname);
    if (org) {
      const has = repos.map((r, i) => ({ id: i + 1, full_name: r.path, default_branch: 'main', pushed_at: '1', archived: !!r.archived, fork: !!r.fork })).filter((r) => r.full_name.startsWith(`${org[1]}/`));
      return has.length ? json(res, 200, has) : json(res, 404, { message: 'Not Found' });
    }
    const file = /^\/api\/v3\/repos\/(.+)\/contents\/\.git-board\.toml$/.exec(url.pathname);
    if (file && repos.some((r) => r.path === file[1])) {
      try {
        const text = execFileSync('git', ['--git-dir', join(dir, `${file[1]}.git`), 'show', 'HEAD:.git-board.toml'], { stdio: ['ignore', 'pipe', 'ignore'] });
        return json(res, 200, { encoding: 'base64', content: text.toString('base64') });
      } catch { /* it has none */ }
    }
    const list = /^\/api\/v3\/repositories\/(\d+)\/issues(\/comments|\/1\/comments)?$/.exec(url.pathname);
    const repo = list && repos[Number(list[1]) - 1];
    if (repo) {
      const at = '2026-01-02T12:00:00Z';
      const of = { created_at: at, updated_at: at, user: { id: 2, login: 'sam' } };
      const page = `http://${req.headers.host}/${repo.path}/issues/1`;
      if (!repo.issue) return json(res, 200, []);
      if (list[2]) return json(res, 200, [{ ...of, id: 1, body: 'By Friday.', issue_url: page }]);
      return json(res, 200, [{ ...of, id: 1, number: 1, title: repo.issue, body: 'Two reams.', state: 'open', html_url: page, labels: [], assignees: [], comments: 1 }]);
    }
    json(res, 404, { message: 'Not Found' });
  });
}
