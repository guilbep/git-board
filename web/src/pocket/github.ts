// GitHub's API, from the browser with the person's own token: no server of
// git-board's stands between.
import { Limited, Moved, Offline, Refused, about, same } from './asking.ts';
import { keyOf, type About, type Changed, type Check, type Choices, type Comment, type Edit, type Issue, type Label, type Note, type Pull, type Review, type Say, type Tick, type Way } from './types.ts';
import { ticked } from './boxes.ts';
import { whole } from './whole.ts';

const API = 'https://api.github.com';

export async function ask(token: string, method: string, url: string, body?: unknown, may = '“Issues: read and write”'): Promise<Response> {
  const init: RequestInit = {
    method,
    cache: 'no-cache', // the browser sends the ETag it has: what did not change costs nothing
    headers: { Authorization: `Bearer ${token}`, Accept: 'application/vnd.github.html+json' },
  };
  if (body !== undefined) init.body = JSON.stringify(body);
  return answer(url, init, may);
}

async function answer(url: string, init: RequestInit, may: string): Promise<Response> {
  const r = await whole(url.startsWith(API) ? url : API + url, init);
  if (!r) throw new Offline('GitHub does not answer.');
  if (r.ok) return r;
  if (r.status >= 500) throw new Offline(`GitHub has a problem (${r.status}).`);
  const said = ((await r.json().catch(() => ({}))) as { message?: string }).message ?? '';
  throw refusal(r, said, may);
}

function refusal(r: Response, said: string, may: string): Refused {
  // its second limit, for many at once, is told in words alone
  const limit = r.status === 429 || r.headers.get('X-RateLimit-Remaining') === '0' || /rate limit/i.test(said);
  return limit ? new Limited(r.status, 'GitHub asks to wait: too many requests.') : new Refused(r.status, why(r, said, may));
}
function why(r: Response, said: string, may: string): string {
  if (r.status === 401) return 'GitHub does not accept this token any more. Log in again in Settings, or make a new one.';
  if (r.headers.get('X-GitHub-SSO')) return 'This organisation asks you to allow the token for its single sign-on, on GitHub.';
  if (r.status === 403 && /workflow/.test(said)) return 'It changes a workflow of GitHub’s Actions, which Pocket may not do. Merge this one on GitHub.';
  if (r.status === 403 || r.status === 404) return `This token may not do that here. It needs ${may} for this repository.`;
  return said || `GitHub says no (${r.status}).`;
}

async function* pages<T>(token: string, url: string, may?: string): AsyncGenerator<T[]> {
  for (let next: string | undefined = url; next; ) {
    const r: Response = await ask(token, 'GET', next, undefined, may);
    yield (await r.json()) as T[];
    next = /<([^>]+)>;\s*rel="next"/.exec(r.headers.get('Link') ?? '')?.[1];
  }
}

export async function whoAmI(token: string): Promise<string> {
  return ((await (await ask(token, 'GET', '/user')).json()) as { login: string }).login;
}

interface RawRepo { full_name: string; name: string; owner: { login: string }; has_issues: boolean; archived: boolean; description?: string | null; language?: string | null; topics?: string[]; pushed_at?: string | null }
export async function repos(token: string): Promise<{ full: string; owner: string; name: string; about: About }[]> {
  const out: { full: string; owner: string; name: string; about: About }[] = [];
  const add = (p: RawRepo[]) => out.push(...p.filter((r) => r.has_issues && !r.archived).map((r) => ({ full: r.full_name, owner: r.owner.login, name: r.name, about: { text: r.description ?? '', language: r.language ?? '', topics: r.topics ?? [], changed: r.pushed_at ?? '' } })));
  if (!token.startsWith('ghu_')) for await (const p of pages<RawRepo>(token, '/user/repos?per_page=100&sort=pushed')) add(p);
  else {
    // a login: what the person chose for the application, owner by owner
    const { installations } = (await (await ask(token, 'GET', '/user/installations?per_page=100')).json()) as { installations: { id: number; suspended_at?: string | null }[] };
    for (const i of installations.filter((x) => !x.suspended_at)) {
      for await (const p of pages<never>(token, `/user/installations/${i.id}/repositories?per_page=100`)) add((p as unknown as { repositories: RawRepo[] }).repositories);
    }
  }
  return out;
}

const CODE = '“Contents: read”';
export async function folder(token: string, repo: string, path: string): Promise<string[]> {
  const list = (await (await ask(token, 'GET', `/repos/${repo}/contents/${path}`, undefined, CODE)).json()) as { name: string }[];
  return Array.isArray(list) ? list.map((f) => f.name) : [];
}
export const file = async (token: string, repo: string, path: string) => ((await (await ask(token, 'GET', `/repos/${repo}/contents/${path}`, undefined, CODE)).json()) as { content?: string }).content ?? '';

interface RawIssue {
  number: number; title: string; body_html?: string | null; state: string; pull_request?: unknown; user: { login: string } | null; assignees?: { login: string }[] | null;
  labels: (string | Label)[]; comments: number; created_at: string; updated_at: string;
}
export const issueOf = (repo: string, i: RawIssue): Issue => ({
  key: keyOf(repo, i.number), repo, number: i.number, title: i.title, html: i.body_html ?? '', open: i.state === 'open', pull: !!i.pull_request,
  author: i.user?.login ?? 'ghost', assignees: (i.assignees ?? []).map((a) => a.login),
  labels: i.labels.map((l) => (typeof l === 'string' ? { name: l, color: '' } : { name: l.name, color: l.color })),
  comments: i.comments, created: i.created_at, updated: i.updated_at,
});

// issues are a repository's: the open ones at first, then all that changed
// since, the closed ones too. Oldest change first, so a list cut short goes on
// from its last one
export async function* issues(token: string, repo: string, since: string): AsyncGenerator<Issue[]> {
  const q = since ? `state=all&since=${encodeURIComponent(since)}` : 'state=open';
  for await (const p of pages<RawIssue>(token, `/repos/${repo}/issues?${q}&sort=updated&direction=asc&per_page=100`)) yield p.map((i) => issueOf(repo, i));
}
export const issue = async (token: string, repo: string, n: number) => issueOf(repo, (await (await ask(token, 'GET', `/repos/${repo}/issues/${n}`)).json()) as RawIssue);

interface RawComment { id: number; user: { login: string } | null; body_html?: string; created_at: string }
const commentOf = (c: RawComment): Comment => ({ id: c.id, author: c.user?.login ?? 'ghost', html: c.body_html ?? '', created: c.created_at });
export async function comments(token: string, repo: string, n: number): Promise<Comment[]> {
  const out: Comment[] = [];
  for await (const p of pages<RawComment>(token, `/repos/${repo}/issues/${n}/comments?per_page=100`)) out.push(...p.map(commentOf));
  return out;
}

export const addComment = async (token: string, repo: string, n: number, body: string) => void (await ask(token, 'POST', `/repos/${repo}/issues/${n}/comments`, { body }));
export const addIssue = async (token: string, repo: string, title: string, body: string) => issueOf(repo, (await (await ask(token, 'POST', `/repos/${repo}/issues`, { title, body })).json()) as RawIssue);
export const setOpen = async (token: string, repo: string, n: number, open: boolean) => issueOf(repo, (await (await ask(token, 'PATCH', `/repos/${repo}/issues/${n}`, { state: open ? 'open' : 'closed' })).json()) as RawIssue);

export async function choices(token: string, repo: string): Promise<Choices> {
  const labels: Label[] = [];
  const people: string[] = [];
  for await (const p of pages<Label>(token, `/repos/${repo}/labels?per_page=100`)) labels.push(...p.map((l) => ({ name: l.name, color: l.color })));
  for await (const p of pages<{ login: string }>(token, `/repos/${repo}/assignees?per_page=100`)) people.push(...p.map((u) => u.login));
  return { labels, people, at: new Date().toISOString() };
}

// a text is written whole, so it is read just before. GitHub may still show the
// one before our last change: then ours is the one to go on from
const wrote = new Map<string, RawText>();
type RawText = RawIssue & { body: string | null };
async function tick(token: string, repo: string, n: number, ticks: Tick[]): Promise<void> {
  const at = `/repos/${repo}/issues/${n}`;
  const full = async (method: string, body?: unknown) =>
    (await (await answer(at, { method, cache: 'no-cache', headers: { Authorization: `Bearer ${token}`, Accept: 'application/vnd.github.full+json' }, ...(body ? { body: JSON.stringify(body) } : {}) }, '“Issues: read and write”')).json()) as RawText;
  let now = await full('GET');
  const ours = wrote.get(at);
  if (ours && ours.updated_at > now.updated_at) now = ours;
  const body = ticked(now.body ?? '', now.body_html ?? '', repo, ticks);
  if (body !== now.body) wrote.set(at, await full('PATCH', { body }));
}

// edit may run twice, after an answer that was lost: each step then finds its
// work done
export async function edit(token: string, repo: string, n: number, e: Edit): Promise<Issue> {
  const at = `/repos/${repo}/issues/${n}`;
  if (e.ticks) await tick(token, repo, n, e.ticks);
  if (e.title) {
    const now = (await issue(token, repo, n)).title;
    if (now !== e.title.to && now !== e.title.was) throw new Moved(now);
    if (now !== e.title.to) await ask(token, 'PATCH', at, { title: e.title.to });
  }
  if (e.labels?.add.length) await ask(token, 'POST', `${at}/labels`, { labels: e.labels.add.map((l) => l.name) });
  for (const l of e.labels?.drop ?? []) {
    await ask(token, 'DELETE', `${at}/labels/${encodeURIComponent(l)}`).catch((x: unknown) => {
      if (!(x instanceof Refused) || x.status !== 404) throw x; // gone already
    });
  }
  if (e.people?.add.length) await ask(token, 'POST', `${at}/assignees`, { assignees: e.people.add });
  if (e.people?.drop.length) await ask(token, 'DELETE', `${at}/assignees`, { assignees: e.people.drop });
  const now = await issue(token, repo, n);
  const ours = wrote.get(at);
  return ours && ours.updated_at > now.updated ? issueOf(repo, ours) : now;
}

const PULLS = '“Pull requests: read and write”';
interface RawPull {
  state: string; draft?: boolean; merged: boolean; mergeable_state?: string; user: { login: string } | null; additions: number; deletions: number; changed_files: number;
  head: { sha: string; ref: string }; base: { ref: string };
}
interface RawFile { filename: string; previous_filename?: string; status: string; additions: number; deletions: number; patch?: string }
interface RawReview { user: { login: string } | null; state: string; commit_id: string | null; body_html?: string; submitted_at?: string }
const pullAt = async (token: string, repo: string, n: number) => (await (await ask(token, 'GET', `/repos/${repo}/pulls/${n}`, undefined, PULLS)).json()) as RawPull;

// An administrator's merge by the API goes past the branch's rules without a
// word. So these two states stop it here.
const blocked = (p: RawPull) =>
  p.mergeable_state === 'blocked' ? `The rules of ${p.base.ref} are not met yet: a review or a check is missing.` : p.mergeable_state === 'behind' ? `${p.base.ref} has newer commits, and its rules ask for them here first.` : undefined;

export async function pull(token: string, repo: string, n: number): Promise<Pull> {
  const p = await pullAt(token, repo, n);
  const files: Changed[] = [];
  const reviews: Review[] = [];
  let checks: Check[] = [];
  let noChecks: string | undefined;
  await Promise.all([
    (async () => {
      for await (const l of pages<RawFile>(token, `/repos/${repo}/pulls/${n}/files?per_page=100`, PULLS)) files.push(...l.map((f) => ({ name: f.filename, was: f.previous_filename, how: f.status, add: f.additions, cut: f.deletions, patch: f.patch ?? '' })));
    })(),
    (async () => {
      const as: Record<string, Review['is']> = { APPROVED: 'approved', CHANGES_REQUESTED: 'changes', COMMENTED: 'comment' };
      for await (const l of pages<RawReview>(token, `/repos/${repo}/pulls/${n}/reviews?per_page=100`, PULLS))
        for (const r of l) if (as[r.state]) reviews.push({ author: r.user?.login ?? 'ghost', is: as[r.state]!, sha: r.commit_id ?? '', html: r.body_html ?? '', at: r.submitted_at ?? '' });
    })(),
    checksOf(token, repo, p.head.sha).then((c) => (checks = c), (e: unknown) => {
      if (!about(e)) throw e;
      noChecks = e.message;
    }),
  ]);
  return {
    key: keyOf(repo, n), at: new Date().toISOString(), sha: p.head.sha, author: p.user?.login ?? 'ghost', from: p.head.ref, into: p.base.ref,
    is: p.merged ? 'merged' : p.state !== 'open' ? 'closed' : p.draft ? 'draft' : 'open', conflicts: p.mergeable_state === 'dirty', blocked: blocked(p),
    add: p.additions, cut: p.deletions, count: p.changed_files, files, reviews, checks, noChecks,
  };
}

// the checks of a commit come from three places: GitHub's checks, which a
// fine-grained token may be refused; the runs of its Actions, which stand in
// for them; and the statuses of other services
export async function checksOf(token: string, repo: string, sha: string): Promise<Check[]> {
  const may = '“Actions: read” and “Commit statuses: read”';
  const end = (status: string, c: string | null): Check['is'] => (status !== 'completed' ? 'running' : c === 'success' ? 'passed' : c === 'skipped' || c === 'neutral' ? 'skipped' : 'failed');
  type Run = { name: string; status: string; conclusion: string | null; html_url: string };
  const list = async (url: string, key: string) => ((await (await ask(token, 'GET', url, undefined, may)).json()) as Record<string, Run[]>)[key] ?? [];
  const runs = list(`/repos/${repo}/commits/${sha}/check-runs?per_page=100`, 'check_runs').catch((e: unknown) => {
    if (about(e)) return list(`/repos/${repo}/actions/runs?head_sha=${sha}&per_page=100`, 'workflow_runs');
    throw e;
  });
  const statuses = ask(token, 'GET', `/repos/${repo}/commits/${sha}/status?per_page=100`, undefined, may).then(
    async (r) => ((await r.json()) as { statuses: { context: string; state: string; target_url: string | null }[] }).statuses,
    (e: unknown) => {
      if (about(e)) return [];
      throw e;
    },
  );
  const [a, b] = await Promise.all([runs, statuses]);
  return [
    ...a.map((r) => ({ name: r.name, is: end(r.status, r.conclusion), url: r.html_url })),
    ...b.map((s) => ({ name: s.context, is: s.state === 'success' ? 'passed' as const : s.state === 'pending' ? 'running' as const : 'failed' as const, url: s.target_url ?? '' })),
  ];
}

// review says yes or no to the commit that the person read, and to no other
export async function review(token: string, repo: string, n: number, sha: string, say: Say, body: string, notes: Note[]): Promise<void> {
  if ((await pullAt(token, repo, n)).head.sha !== sha) throw new Refused(409, 'The changes moved since you read them. Read them again.');
  await ask(token, 'POST', `/repos/${repo}/pulls/${n}/reviews`, {
    commit_id: sha, event: { yes: 'APPROVE', no: 'REQUEST_CHANGES', note: 'COMMENT' }[say], ...(body.trim() ? { body } : {}),
    ...(notes.length ? { comments: notes.map((x) => ({ path: x.path, line: x.line, side: x.old ? 'LEFT' : 'RIGHT', body: x.text })) } : {}),
  }, PULLS);
}

export async function ways(token: string, repo: string): Promise<Way[]> {
  const r = (await (await ask(token, 'GET', `/repos/${repo}`)).json()) as { permissions?: { push?: boolean }; allow_merge_commit?: boolean; allow_squash_merge?: boolean; allow_rebase_merge?: boolean };
  if (r.permissions && !r.permissions.push) return [];
  const all = ([['merge', r.allow_merge_commit], ['squash', r.allow_squash_merge], ['rebase', r.allow_rebase_merge]] as const).filter(([, yes]) => yes).map(([w]) => w);
  return all.length ? all : ['merge']; // a token without the right for it does not see them
}
export async function merge(token: string, repo: string, n: number, read: Pull, way: Way): Promise<void> {
  let p = await pullAt(token, repo, n);
  // GitHub works it out after each push, for a few seconds
  for (let i = 0; i < 5 && p.state === 'open' && (p.mergeable_state ?? 'unknown') === 'unknown'; i++) {
    await new Promise((done) => setTimeout(done, 1000));
    p = await pullAt(token, repo, n);
  }
  if (p.head.sha !== read.sha || p.base.ref !== read.into) throw new Refused(409, 'The changes moved since you read them. Read them again.');
  if ((p.mergeable_state ?? 'unknown') === 'unknown') throw new Refused(409, 'GitHub still works out if it can be merged. Try again in a minute.');
  const no = blocked(p);
  if (no) throw new Refused(409, no);
  await ask(token, 'PUT', `/repos/${repo}/pulls/${n}/merge`, { sha: read.sha, merge_method: way }, '“Contents: read and write”').catch((e: unknown) => {
    if (e instanceof Refused && e.status === 409) throw new Refused(409, 'The changes moved since you read them. Read them again.');
    throw e;
  });
}

// asked are the open pull requests that wait for this person's review
export async function asked(token: string, login: string): Promise<string[]> {
  const r = (await (await ask(token, 'GET', `/search/issues?per_page=100&q=${encodeURIComponent(`is:open is:pr review-requested:${login}`)}`)).json()) as { items: { number: number; repository_url: string }[] };
  return r.items.map((i) => keyOf(i.repository_url.split('/').slice(-2).join('/'), i.number));
}

// A request that got no answer may have been done all the same. These look
// for what it would have made, by the same person since the first try.
async function raw<T>(token: string, url: string): Promise<T[]> {
  const init = { cache: 'no-cache' as const, headers: { Authorization: `Bearer ${token}`, Accept: 'application/vnd.github.raw+json' } };
  return (await (await answer(url, init, '“Issues: read and write”')).json()) as T[];
}
export async function commentThere(token: string, repo: string, n: number, login: string, body: string, since: string): Promise<boolean> {
  const got = await raw<{ user: { login: string } | null; body: string; created_at: string }>(token, `/repos/${repo}/issues/${n}/comments?per_page=100&since=${encodeURIComponent(since)}`);
  return got.some((c) => c.user?.login === login && c.created_at >= since && same(c.body, body));
}
export async function issueThere(token: string, repo: string, login: string, title: string, body: string, since: string): Promise<number | undefined> {
  const got = await raw<RawIssue & { body: string | null }>(token, `/repos/${repo}/issues?state=all&per_page=100&creator=${encodeURIComponent(login)}&since=${encodeURIComponent(since)}`);
  return got.find((i) => i.created_at >= since && i.title === title.trim() && same(i.body, body))?.number;
}
