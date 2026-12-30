// The e2e boards: this checkout's git-board, built with web/dist
// inside, serving throwaway repositories. On E2E_PORT, the e2e board: a
// .git-board.toml with fields and no [forges] table, and an origin on
// GitHub, so its forge is found in the remotes, as on a fresh clone. A fake
// GitHub (E2E_PORT + 1, one for every set) answers what the server asks of it, so nothing
// leaves this machine: git never reaches origin either, its first look
// fails at once. On E2E_PORT + 5, the Markdown board: board.datastore =
// markdown:issues, kept elsewhere than git, an origin all the same, and
// attachments on, to a fake S3 (E2E_PORT + 2) that keeps what it is put.
// On E2E_PORT + 3, the clone board: a fresh clone of a local origin that
// holds two issues, whose first open pulls them (clone.spec.ts). On
// E2E_PORT + 6, the new board: no file, no origin, no identity (start.spec.ts).
// On E2E_PORT + 10, the verify board (verifyrun.spec.ts): its base declares
// a check, with a signing key and its signers file, and the fake GitHub
// merges its pull requests as a merge commit of their own. On E2E_PORT +
// 11, home (home.spec.ts), over a folder of two repositories; on E2E_PORT
// + 12 a forge with an organization, lab, for it to add (fakelab.mjs).
// On E2E_PORT + 13 the hosted board: people log in at its forge, on + 14
// (fakelogin.mjs). On E2E_PORT + 15 a Library (hosted.spec.ts), its forge
// on + 16.
// Playwright's webServer runs this; it lives until killed. It starts
// E2E_WORKERS sets of these boards, the next set 20 ports up.
import { execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { cpSync, existsSync, mkdirSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fakeLab } from './fakelab.mjs';
import { fakeLogin } from './fakelogin.mjs';

const root = resolve(import.meta.dirname, '../..');
const port = Number(process.env.E2E_PORT ?? '18421');
const bin = join(root, 'web/e2e/.bin/git-board');
const boardgen = join(root, 'web/e2e/.bin/boardgen');
// E2E_DIR: the tests read the files there (playwright.config.ts names it)
const dirOf = (p) => join(tmpdir(), `git-board-e2e-${p}`);
const tokenOf = (p) => `e2e-token-${p}`;

if (!process.env.E2E_SET) await parent();
else await set();

// The parent: one fake GitHub, one build, E2E_WORKERS sets of boards (one
// per Playwright worker, each its own process: their git commands run side
// by side) on E2E_PORT, E2E_PORT + 20, ... Once every set answers, it
// answers on E2E_PORT + 9 (playwright.config.ts waits on that).
async function parent() {
  const t0 = Date.now();
  const at = (what) => console.error(`e2e: ${what} at ${((Date.now() - t0) / 1000).toFixed(1)} s`);
  const workers = Number(process.env.E2E_WORKERS ?? '1');
  const ports = Array.from({ length: workers }, (_, i) => port + 20 * i);
  // the fake GitHub, shared: the binary has its URL built in. A set's
  // GITHUB_TOKEN says whose repository and pull requests a request is about
  const sets = new Map(ports.flatMap((p) => [[tokenOf(p), { work: dirOf(p), pulls: [] }], [tokenOf(p + 10), { work: dirOf(p), repo: 'verify', merges: true, pulls: [] }], [tokenOf(p + 4), { work: dirOf(p), pulls: [], issues: [] }]]));
  const github = fakeGitHub((req) => sets.get((req.headers.authorization ?? '').split(' ').pop()));
  const api = `http://127.0.0.1:${port + 1}`;
  await new Promise((ok) => github.listen(port + 1, '127.0.0.1', ok));
  // E2E_SKIP_BUILD=1 reuses web/dist and the binaries. Otherwise both are
  // built, each time: vite takes 2 s, and go's build cache, keyed by the
  // sources' content, makes the binaries cheap when nothing changed. A
  // check on file times would save 2 s and could serve a stale page.
  if (!process.env.E2E_SKIP_BUILD) {
    sh('npm', ['run', 'build'], join(root, 'web'), process.env);
    sh('go', ['build', '-ldflags', `-X github.com/guilbep/git-board/app.GitHubAPI=${api}`, '-o', bin, './cmd/git-board'], root, process.env);
    sh('go', ['build', '-buildvcs=false', '-o', boardgen, './cmd/boardgen'], root, process.env); // no commit inside: the same sources, the same hash
    at('built');
  }
  // the long board (storm.spec.ts): boardgen's 3,000 issues, a third
  // closed, so is:closed pages past the table's windowing. Made once for a
  // boardgen binary, kept by its hash: a boardgen changed makes it anew
  const longTemplate = join(tmpdir(), `git-board-e2e-long-${createHash('sha256').update(readFileSync(boardgen)).digest('hex').slice(0, 16)}`);
  if (!existsSync(longTemplate)) {
    const making = `${longTemplate}.${process.pid}`;
    rmSync(making, { recursive: true, force: true });
    sh(boardgen, ['-n', '3000', '-seed', '1', making], root, process.env);
    renameSync(making, longTemplate); // whole or not there: a run stopped halfway leaves none
    at('long board made');
  }
  const children = ports.map((p) =>
    spawn(process.execPath, [import.meta.filename], { stdio: 'inherit', env: { ...process.env, E2E_SET: '1', E2E_LONG: longTemplate, E2E_PORT: String(p), E2E_DIR: dirOf(p) } }),
  );
  // one set gone, or a signal: all go
  process.on('exit', () => children.forEach((c) => c.kill()));
  for (const c of children) c.on('exit', (code) => process.exit(code ?? 1));
  for (const sig of ['SIGINT', 'SIGTERM']) process.on(sig, () => process.exit(0));
  await Promise.all(ports.map((p) => answers(p)));
  createServer((_, res) => res.end('ready')).listen(port + 9, '127.0.0.1');
  at(`${workers} sets of boards on :${ports.join(', :')}, GitHub at ${api}, ready`);
}

// the fake GitHub: GET /repos/<owner>/<repo> is the repository, as named;
// POST /graphql, o's Project 1 (project.spec.ts): a Status field, and one
// item, an issue no board here has. o/r's pull requests (cycle.spec.ts):
// opened, edited and merged here, found by their head branch; the base's
// rules require none. of(req) is the set that asks.
function fakeGitHub(of) {
  const project = {
    id: 'PVT_o', title: 'The e2e Project',
    fields: { nodes: [{ id: 'F-status', name: 'Status', dataType: 'SINGLE_SELECT', options: [{ id: 'o-ready', name: 'Ready' }, { id: 'o-done', name: 'Done' }] }] },
    items: { pageInfo: { hasNextPage: false, endCursor: '1' }, nodes: [{ id: 'PVTI_1', content: { __typename: 'Issue', number: 77, url: 'https://github.com/o/elsewhere/issues/77', title: 'Elsewhere' },
      fieldValues: { nodes: [{ __typename: 'ProjectV2ItemFieldSingleSelectValue', name: 'Ready', field: { name: 'Status' } }] } }] },
  };
  const prNode = (p) => ({
    number: p.number, url: `https://github.com/o/r/pull/${p.number}`, state: p.state, isDraft: false, title: p.title, body: p.body,
    baseRefName: p.base, headRefOid: p.sha, mergeCommit: p.state === 'MERGED' ? { oid: p.merge ?? p.sha } : null, headRepository: { nameWithOwner: 'o/r' },
    author: { login: 'e2e' }, reviewDecision: '', mergeable: 'MERGEABLE', mergeStateStatus: 'CLEAN',
    latestOpinionatedReviews: { nodes: [] }, reviewRequests: { nodes: [] }, commits: { nodes: [] },
  });
  return createServer((req, res) => {
    const url = (req.url ?? '').split('?')[0];
    res.setHeader('Content-Type', 'application/json');
    let body = '';
    req.on('data', (c) => (body += c));
    req.on('end', () => {
      const json = body ? JSON.parse(body) : {};
      const s = of(req);
      // the refused board's token (foundforge.spec.ts): GitHub's 401, on every route
      if ((req.headers.authorization ?? '').split(' ').pop() === 'e2e-refused') return res.writeHead(401).end('{"message":"Bad credentials"}');
      if (req.method === 'POST' && url === '/graphql') {
        const { variables } = json;
        if (variables.head !== undefined) {
          const nodes = (s?.pulls ?? []).filter((p) => p.head === variables.head).reverse().map(prNode);
          return res.end(JSON.stringify({ data: { repository: { pullRequests: { nodes } } } }));
        }
        if (json.query.includes('projectsV2(')) {
          const nodes = [{ number: 1, title: project.title }];
          return res.end(JSON.stringify({ data: { repositoryOwner: variables.owner === 'o' ? { projectsV2: { nodes } } : null } }));
        }
        const p = variables.owner === 'o' && variables.n === 1 ? project : null;
        return res.end(JSON.stringify({ data: { repositoryOwner: { projectV2: p } } }));
      }
      if (url.startsWith('/repos/o/r/rules/branches/')) return res.end('[]');
      if (req.method === 'POST' && url === '/repos/o/r/pulls') {
        if (!s) return res.writeHead(401).end('{"message":"Bad credentials"}');
        // the head's commit: the branch's, as git has it in the e2e repository
        const sha = gitIn(s, 'rev-parse', `refs/remotes/origin/${json.head}`);
        const p = { number: s.pulls.length + 1, state: 'OPEN', title: json.title, body: json.body, base: json.base, head: json.head, sha };
        s.pulls.push(p);
        return res.end(JSON.stringify({ number: p.number, html_url: `https://github.com/o/r/pull/${p.number}` }));
      }
      // the found board's token (sendask.spec.ts): o/r takes issues, and keeps them
      if (s?.issues) {
        if (url === '/user') return res.end('{"id":9,"login":"e2e"}');
        if (url === '/repos/o/r/releases') return res.end('[]');
        if (url === '/repos/o/r/issues' && req.method === 'GET') return res.end(JSON.stringify(s.issues));
        if (url === '/repos/o/r/issues' && req.method === 'POST') {
          const n = s.issues.length + 1;
          const at = new Date().toISOString();
          s.issues.push({ id: n, node_id: `I_${n}`, number: n, title: json.title, body: json.body, state: 'open', html_url: `https://github.com/o/r/issues/${n}`, user: { id: 9, login: 'e2e' }, labels: [], assignees: [], comments: 0, created_at: at, updated_at: at });
          return res.writeHead(201).end(JSON.stringify(s.issues[n - 1]));
        }
      }
      const pm = /^\/repos\/o\/r\/pulls\/(\d+)(\/merge)?$/.exec(url);
      const pull = pm ? s?.pulls[Number(pm[1]) - 1] : undefined;
      if (pull && req.method === 'PATCH') {
        Object.assign(pull, { title: json.title, body: json.body });
        return res.end('{}');
      }
      if (pull && pm[2] && req.method === 'PUT') {
        if (json.sha !== pull.sha) return res.writeHead(409).end('{"message":"Head branch was modified"}');
        pull.state = 'MERGED';
        // the verify board's: a merge commit, on origin's base as a fetch brings it
        if (s.merges) {
          const base = `refs/remotes/origin/${pull.base}`;
          const tree = gitIn(s, 'merge-tree', '--write-tree', base, pull.sha).split('\n')[0];
          pull.merge = gitIn(s, 'commit-tree', tree, '-p', base, '-p', pull.sha, '-m', `Merge pull request #${pull.number}`);
          gitIn(s, 'update-ref', base, pull.merge);
        }
        return res.end('{"merged":true}');
      }
      const m = /^\/repos\/([^/]+)\/([^/]+)$/.exec(url);
      if (!m) return res.writeHead(404).end('{"message":"Not Found"}');
      if (s && req.method === 'PATCH') s.private = json.private; // a repository that turns public (cycle.spec.ts)
      res.end(JSON.stringify({ id: 1, full_name: `${m[1]}/${m[2]}`, private: !!s?.private }));
    });
  });
}

// git in a set's repository, as the e2e boards run it
function gitIn(s, ...args) {
  const env = { ...process.env, HOME: join(s.work, 'home'), XDG_CONFIG_HOME: join(s.work, 'home', '.config'), GIT_CONFIG_NOSYSTEM: '1', GIT_AUTHOR_NAME: 'E2E', GIT_AUTHOR_EMAIL: 'e2e@example.com', GIT_COMMITTER_NAME: 'E2E', GIT_COMMITTER_EMAIL: 'e2e@example.com' };
  return execFileSync('git', args, { cwd: join(s.work, s.repo ?? 'repo'), env }).toString().trim();
}

function sh(cmd, args, cwd, e) {
  execFileSync(cmd, args, { cwd, stdio: 'inherit', env: e });
}

// a board's /api/board answers on p, or home's page
async function answers(p, path = '/api/board') {
  for (let i = 0; i < 600; i++) {
    if (await fetch(`http://127.0.0.1:${p}${path}`).then((r) => r.ok, () => false)) return;
    await new Promise((ok) => setTimeout(ok, 100));
  }
  throw new Error(`the board on :${p} didn't answer`);
}

// One set of boards, on E2E_PORT and the ports after it, in E2E_DIR.
async function set() {
  const work = process.env.E2E_DIR;
  rmSync(work, { recursive: true, force: true });
  mkdirSync(work, { recursive: true });

  // the fake S3: a signed PUT is kept, by its path; a GET answers it
  const s3Objects = new Map();
  const s3 = createServer((req, res) => {
    if (req.method === 'PUT' && req.headers.authorization) {
      const chunks = [];
      req.on('data', (c) => chunks.push(c));
      req.on('end', () => {
        s3Objects.set(req.url, Buffer.concat(chunks));
        res.end();
      });
      return;
    }
    const kept = s3Objects.get(req.url ?? '');
    if (req.method === 'GET' && kept) return res.end(kept);
    res.writeHead(403).end('<Error><Code>AccessDenied</Code></Error>');
  });
  await new Promise((ok) => s3.listen(port + 2, '127.0.0.1', ok));

  // a gh that answers nothing comes first on PATH: GITHUB_TOKEN is each
  // board's only token. With a real gh login beside it, the token's check
  // asks api.github.com which of the two GitHub takes (forge/github
  // lookupAt), and the tests then run on the developer's own login
  const nogh = join(work, 'nogh');
  mkdirSync(nogh);
  writeFileSync(join(nogh, 'gh'), '#!/bin/sh\nexit 1\n', { mode: 0o755 });
  const env = {
    ...process.env,
    PATH: `${nogh}:${process.env.PATH}`,
    HOME: join(work, 'home'), // no global git config, no credential helper
    XDG_CONFIG_HOME: join(work, 'home', '.config'), // a person's own, when it is set, is before HOME
    XDG_CACHE_HOME: join(work, 'home', '.cache'),
    GIT_CONFIG_NOSYSTEM: '1',
    GITHUB_TOKEN: tokenOf(port), // the fake GitHub knows the set by it
    GIT_AUTHOR_NAME: 'E2E', GIT_AUTHOR_EMAIL: 'e2e@example.com',
    GIT_COMMITTER_NAME: 'E2E', GIT_COMMITTER_EMAIL: 'e2e@example.com',
    GIT_ALLOW_PROTOCOL: 'file', // git reaches local paths only: origin, git@github.com:o/r.git, can't be read
  };
  const run = (cmd, args, cwd) => sh(cmd, args, cwd, env);

  // a repository at dir with its file and an origin, committed
  function repo(dir, origin, toml, config = {}) {
    mkdirSync(dir, { recursive: true });
    run('git', ['init', '-q', '-b', 'main'], dir);
    run('git', ['config', 'commit.gpgsign', 'false'], dir);
    for (const [k, v] of Object.entries(config)) run('git', ['config', k, v], dir);
    run('git', ['remote', 'add', 'origin', origin], dir);
    writeFileSync(join(dir, '.git-board.toml'), toml);
    run('git', ['add', '.'], dir);
    run('git', ['commit', '-q', '-m', 'the e2e board'], dir);
  }

  mkdirSync(env.HOME, { recursive: true });
  // E2E_TOML: another file instead, a real board's, for a one-off smoke run
  repo(join(work, 'repo'), 'git@github.com:o/r.git', process.env.E2E_TOML ? readFileSync(process.env.E2E_TOML, 'utf8') : readFileSync(join(import.meta.dirname, 'board.toml'), 'utf8'));
  repo(join(work, 'markdown'), 'git@github.com:o/md.git', '[fields.status]\nsingle = true\noptions = ["todo", "done"]\n', { 'board.datastore': 'markdown:issues' });

  // the verify board: a check on the base, a key that signs its results
  // and the signers file naming it; origin/main is the base the rules come from
  const verify = join(work, 'verify');
  const key = join(work, 'verify-key');
  run('ssh-keygen', ['-q', '-t', 'ed25519', '-N', '', '-C', 'e2e', '-f', key], work);
  repo(verify, 'git@github.com:o/r.git', readFileSync(join(import.meta.dirname, 'verify.toml'), 'utf8'), { 'user.signingkey': key, 'user.name': 'E2E', 'user.email': 'e2e@example.com' });
  writeFileSync(join(verify, '.allowed_signers'), `e2e namespaces="git-board-ci" ${readFileSync(`${key}.pub`, 'utf8')}`);
  run('git', ['add', '.allowed_signers'], verify);
  run('git', ['commit', '-q', '-m', 'the signers'], verify);
  run('git', ['update-ref', 'refs/remotes/origin/main', 'main'], verify);

  // the clone board's origin: two issues, written and pushed by a seed
  // clone, then a fresh clone of it, which git clone gives no board
  const origin = join(work, 'origin.git');
  const seed = join(work, 'seed');
  run('git', ['init', '-q', '--bare', '-b', 'main', origin], work);
  mkdirSync(seed);
  run('git', ['init', '-q', '-b', 'main'], seed);
  for (const [k, v] of [['commit.gpgsign', 'false'], ['user.name', 'Seed'], ['user.email', 'seed@example.com']]) run('git', ['config', k, v], seed);
  run('git', ['remote', 'add', 'origin', origin], seed);
  run('git', ['commit', '-q', '--allow-empty', '-m', 'the clone board'], seed);
  run('git', ['push', '-q', 'origin', 'main'], seed);
  run(bin, ['me', '--new'], seed);
  for (const title of ['Seeded alpha', 'Seeded beta']) run(bin, ['new', title], seed);
  run(bin, ['push'], seed);
  run('git', ['clone', '-q', origin, join(work, 'clone')], work);

  // a board served on p, once it answers. One board gone (its port taken:
  // a board left by an earlier run answers instead), or a signal: all go
  const boards = [];
  process.on('exit', () => boards.forEach((b) => b.kill()));
  for (const sig of ['SIGINT', 'SIGTERM']) process.on(sig, () => process.exit(0));
  async function serve(dir, p, more = {}, command = 'serve', path = '/api/board', args = []) {
    const b = spawn(bin, [command, '--addr', `127.0.0.1:${p}`, '--log-level', 'warn', ...(command === 'home' ? ['--no-open'] : []), ...args], { cwd: dir, env: { ...env, ...more }, stdio: 'inherit' });
    boards.push(b);
    b.on('exit', (code) => process.exit(code ?? 1));
    await answers(p, path);
    return b;
  }
  // home's folder: a board with an issue, and a clone that broke
  const clones = join(work, 'clones');
  const maps = join(clones, 'github.com/lab-a/maps');
  repo(maps, 'git@github.com:lab-a/maps.git', '[fields.status]\nsingle = true\noptions = ["todo", "done"]\n[experimental]\nfeatures = ["cycle"]\n', { 'user.name': 'E2E', 'user.email': 'e2e@example.com' });
  run(bin, ['me', '--new'], maps);
  run(bin, ['new', 'Draw the scale', '-b', 'In metres. ![a map](https://pictures.example/map.png)'], maps);
  // another person answers in it, and names them in another issue: news for home
  const ask = (args) => execFileSync('git', args, { cwd: maps, env }).toString().trim();
  const me = ask(['config', 'board.me']);
  const scale = execFileSync(bin, ['ls', '--json', '--jq', '.[0].id'], { cwd: maps, env }).toString().trim();
  run(bin, ['me', '--new', '--name', 'Sam', '--email', 'sam@example.com'], maps);
  run(bin, ['comment', scale, '-b', 'Feet too?'], maps);
  run(bin, ['new', 'Print the legend', '-b', '@E2E In the font of the map.'], maps);
  run('git', ['config', 'board.me', me], maps);
  mkdirSync(join(clones, 'gitlab.example.org/lab-b/old/.git'), { recursive: true });
  // the organization: a repository with an issue, one without a board, and
  // an archived one. Home finds its login in git's credential helper
  const lab = join(work, 'lab');
  for (const [name, title] of [['atlas', 'Fold the map'], ['paper', '']]) {
    const dir = join(work, `lab-${name}`);
    repo(dir, `http://127.0.0.1:${port + 12}/lab/${name}.git`, '[fields.status]\nsingle = true\noptions = ["todo", "done"]\n', { 'user.name': 'E2E', 'user.email': 'e2e@example.com' });
    run('git', ['clone', '-q', '--bare', dir, join(lab, `lab/${name}.git`)], work);
    if (!title) continue;
    run(bin, ['me', '--new'], dir);
    run(bin, ['new', title], dir);
    run('git', ['push', '-q', join(lab, `lab/${name}.git`), 'refs/board/*:refs/board/*'], dir);
  }
  await new Promise((ok) => fakeLab(lab, [{ path: 'lab/atlas' }, { path: 'lab/paper', issue: 'Order the paper' }, { path: 'lab/old', archived: true }], 'e2e-lab').listen(port + 12, '127.0.0.1', ok));
  // the hosted board (forgelogin.spec.ts): people log in at its forge
  const hosted = join(work, 'hosted');
  repo(hosted, `http://127.0.0.1:${port + 14}/lab/atlas.git`, `[fields.status]\nsingle = true\noptions = ["todo", "doing", "done"]\n[roles]\nproject-manager = "lead"\n[forges.lab]\nkind = "gitlab"\nproject = "7"\nhost = "127.0.0.1:${port + 14}"\nsync = true\n[experimental]\nfeatures = ["cycle"]\n`, { 'user.name': 'E2E', 'user.email': 'e2e@example.com' });
  run(bin, ['me', '--new'], hosted);
  run(bin, ['new', 'Fold the map', '-b', 'Along the river.', 'status=todo'], hosted);
  await new Promise((ok) => fakeLogin('7', `http://127.0.0.1:${port + 13}`, 'e2e-app').listen(port + 14, '127.0.0.1', ok));
  // the Library (hosted.spec.ts): three projects with a board, and one without
  const group = { dir: join(work, 'group'), token: 'e2e-server', projects: [
    { id: 1, path: 'lab/maps', about: 'Maps of the lake', sees: ['guest', 'dev'], title: 'Fold the map' },
    { id: 2, path: 'lab/water/soil', about: 'Samples of the ground', sees: ['dev'], title: 'Dry the samples' },
    { id: 3, path: 'lab/exam', about: 'Next exam', sees: [], title: 'Write the questions' },
    { id: 4, path: 'lab/paper', about: '', sees: ['dev'] },
  ] };
  for (const g of group.projects) {
    const dir = join(work, `group-${g.id}`);
    const bare = join(group.dir, `${g.path}.git`);
    repo(dir, `http://127.0.0.1:${port + 16}/${g.path}.git`, '[fields.status]\nsingle = true\noptions = ["todo", "done"]\n[fields.assignee]\n', { 'user.name': 'E2E', 'user.email': 'e2e@example.com' });
    run('git', ['clone', '-q', '--bare', dir, bare], work);
    run('git', ['config', 'http.receivepack', 'true'], bare);
    if (!g.title) continue;
    run(bin, ['me', '--new'], dir);
    run(bin, ['new', g.title, 'assignee=dev'], dir);
    run('git', ['push', '-q', bare, 'refs/board/*:refs/board/*'], dir);
    run('git', ['tag', '-a', 'v1.0.0', '-m', 'The first'], dir);
    run('git', ['push', '-q', bare, 'v1.0.0'], dir);
  }
  await new Promise((ok) => fakeLogin('0', `http://127.0.0.1:${port + 15}`, 'e2e-app', group).listen(port + 16, '127.0.0.1', ok));
  mkdirSync(join(work, 'library'));
  writeFileSync(join(work, 'lab.gitconfig'), '[credential]\n\thelper = "!f() { echo username=ana; echo password=e2e-lab; }; f"\n');
  // the new board (start.spec.ts): a repository with no file, no origin,
  // no identity and no issue, as on a first run
  mkdirSync(join(work, 'new'));
  run('git', ['init', '-q', '-b', 'main'], join(work, 'new'));
  // the long board (storm.spec.ts), the parent's copied
  cpSync(process.env.E2E_LONG, join(work, 'long'), { recursive: true });
  // the found boards (foundforge.spec.ts): no [forges], an origin on
  // GitHub, so the forge is found in the remotes. On E2E_PORT + 4 the
  // fake GitHub takes the token, on E2E_PORT + 8 it refuses it
  const foundToml = '[fields.status]\nsingle = true\noptions = ["todo", "done"]\n';
  repo(join(work, 'found'), 'git@github.com:o/r.git', foundToml);
  repo(join(work, 'refused'), 'git@github.com:o/r.git', foundToml);
  await Promise.all([serve(join(work, 'found'), port + 4, { GITHUB_TOKEN: tokenOf(port + 4) }), serve(join(work, 'refused'), port + 8, { GITHUB_TOKEN: 'e2e-refused' })]);
  await Promise.all([
    serve(join(work, 'markdown'), port + 5, {
      ACCESS_KEY_ID: 'e2e', ACCESS_KEY_SECRET: 'e2e-secret', BUCKET_NAME: 'e2e', UPLOADS_ENDPOINT: `http://127.0.0.1:${port + 2}`,
    }),
    serve(join(work, 'clone'), port + 3),
    serve(join(work, 'new'), port + 6),
    serve(join(work, 'long'), port + 7),
    serve(join(work, 'repo'), port),
    serve(verify, port + 10, { GITHUB_TOKEN: tokenOf(port + 10) }),
    serve(clones, port + 11, { GIT_CONFIG_GLOBAL: join(work, 'lab.gitconfig'), GIT_ALLOW_PROTOCOL: 'http:file' }, 'home', '/home/'),
    serve(hosted, port + 13, { GIT_BOARD_LOGIN_ID: 'app', GIT_BOARD_LOGIN_SECRET: 'e2e-app' }, 'serve', '/', ['--public-url', 'https://board.example.com', '--login']),
    serve(join(work, 'library'), port + 15, { GIT_BOARD_LOGIN_ID: 'app', GIT_BOARD_LOGIN_SECRET: 'e2e-app', GIT_ALLOW_PROTOCOL: 'http:file', GITLAB_TOKEN: 'e2e-server', GITLAB_HOST: `127.0.0.1:${port + 16}` }, 'library', '/', ['--kind', 'gitlab', '--public-url', 'https://board.example.com', `127.0.0.1:${port + 16}/lab`]),
  ]);
  console.log(`e2e board: ${join(work, 'repo')} on :${port}; clone board on :${port + 3}; Markdown board on :${port + 5}; new board on :${port + 6}; long board on :${port + 7}; verify board on :${port + 10}; home on :${port + 11}`);
}
