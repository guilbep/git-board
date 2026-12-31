// GitLab's API, from the browser with the person's own token, for one GitLab:
// the same functions as github.ts. Its texts are Markdown: they are rendered
// here, so they show offline.
import { marked } from 'marked';
import { Limited, Moved, Offline, Refused, about, same } from './asking.ts';
import type { Forge } from './forges.ts';
import { ticked } from './boxes.ts';
import { keyOf, type Changed, type Check, type Comment, type Edit, type Issue, type Label } from './types.ts';
import { whole } from './whole.ts';

interface User { id: number; username: string }
interface RawIssue {
  iid: number; title: string; description: string | null; state: string; author: User | null; assignees: User[] | null; labels: (string | Label)[];
  user_notes_count: number; created_at: string; updated_at: string; references?: { full: string };
}
interface RawPull extends RawIssue { sha: string; draft: boolean; source_branch: string; target_branch: string; has_conflicts: boolean; head_pipeline: { id: number; project_id: number } | null; user?: { can_merge?: boolean } }
interface Note { id: number; body: string; author: User | null; system: boolean; created_at: string }
interface Diff { old_path: string; new_path: string; new_file: boolean; renamed_file: boolean; deleted_file: boolean; diff: string }

export function gitlab(host: string): Forge {
  const api = `https://${host}/api/v4`;
  const pathOf = (repo: string) => repo.slice(host.length + 1);
  const project = (repo: string) => `/projects/${encodeURIComponent(pathOf(repo))}`;
  // a merge request has numbers of its own, beside the issues': it is a
  // negative one here (types.ts, sayNumber)
  const at = (repo: string, n: number) => `${project(repo)}/${n < 0 ? 'merge_requests' : 'issues'}/${Math.abs(n)}`;

  async function ask(token: string, method: string, url: string, body?: unknown): Promise<Response> {
    const init: RequestInit = { method, cache: 'no-cache', headers: { Authorization: `Bearer ${token}`, ...(body === undefined ? {} : { 'Content-Type': 'application/json' }) } };
    if (body !== undefined) init.body = JSON.stringify(body);
    const r = await whole(url.startsWith('https:') ? url : api + url, init);
    if (!r) throw new Offline(`${host} does not answer.`);
    if (r.ok) return r;
    if (r.status >= 500) throw new Offline(`${host} has a problem (${r.status}).`);
    if (r.status === 429) throw new Limited(429, `${host} asks to wait: too many requests.`);
    const said = (await r.json().catch(() => ({}))) as { message?: unknown; error?: string };
    if (r.status === 401) throw new Refused(401, `${host} does not accept this token any more. Log in again in Settings, or make a new one.`);
    if (r.status === 403 || r.status === 404) throw new Refused(r.status, 'You may not do that here, or the token lacks the scope “api”.');
    throw new Refused(r.status, typeof said.message === 'string' ? said.message : said.message ? JSON.stringify(said.message) : (said.error ?? `${host} says no (${r.status}).`));
  }
  const json = async <T>(token: string, url: string) => (await (await ask(token, 'GET', url)).json()) as T;
  async function* pages<T>(token: string, url: string): AsyncGenerator<T[]> {
    for (let next: string | undefined = url; next; ) {
      const r: Response = await ask(token, 'GET', next);
      yield (await r.json()) as T[];
      const link = /<([^>]+)>;\s*rel="next"/.exec(r.headers.get('Link') ?? '')?.[1];
      next = link?.startsWith(`${api}/`) ? link : undefined; // the token goes to no other place
    }
  }
  const every = async <T>(token: string, url: string) => {
    const out: T[] = [];
    for await (const p of pages<T>(token, url)) out.push(...p);
    return out;
  };

  const html = (repo: string, text: string | null) => (text ? (marked.parse(text.replaceAll('](/uploads/', `](https://${host}/${pathOf(repo)}/uploads/`), { async: false, gfm: true }) as string) : '');
  const issueOf = (repo: string, i: RawIssue, pull: boolean): Issue => {
    const number = pull ? -i.iid : i.iid;
    return {
      key: keyOf(repo, number), repo, number, title: i.title, html: html(repo, i.description), open: i.state === 'opened' || i.state === 'locked', pull,
      author: i.author?.username ?? 'ghost', assignees: (i.assignees ?? []).map((a) => a.username),
      labels: i.labels.map((l) => (typeof l === 'string' ? { name: l, color: '' } : { name: l.name, color: l.color.replace('#', '') })),
      comments: i.user_notes_count, created: iso(i.created_at), updated: iso(i.updated_at),
    };
  };
  const commentOf = (repo: string, n: Note): Comment => ({ id: n.id, author: n.author?.username ?? 'ghost', html: html(repo, n.body), created: iso(n.created_at) });
  const raw = (token: string, repo: string, n: number) => json<RawPull>(token, `${at(repo, n)}?with_labels_details=true`);
  const issue = async (token: string, repo: string, n: number) => issueOf(repo, await raw(token, repo, n), n < 0);

  async function* issues(token: string, repo: string, since: string): AsyncGenerator<Issue[]> {
    const q = `${since ? `state=all&updated_after=${encodeURIComponent(since)}` : 'state=opened'}&scope=all&order_by=updated_at&sort=asc&per_page=100&with_labels_details=true`;
    for await (const p of pages<RawIssue>(token, `${project(repo)}/issues?${q}`)) yield p.map((i) => issueOf(repo, i, false));
    try {
      for await (const p of pages<RawIssue>(token, `${project(repo)}/merge_requests?${q}`)) yield p.map((i) => issueOf(repo, i, true));
    } catch (e) {
      if (!about(e)) throw e; // a project without merge requests
    }
  }

  async function checks(token: string, p: RawPull): Promise<Check[]> {
    if (!p.head_pipeline) return [];
    const end = (s: string, may: boolean): Check['is'] => (s === 'success' ? 'passed' : s === 'failed' || s === 'canceled' ? (may ? 'skipped' : 'failed') : s === 'skipped' || s === 'manual' ? 'skipped' : 'running');
    const jobs = await every<{ name: string; status: string; web_url: string; allow_failure: boolean }>(token, `/projects/${p.head_pipeline.project_id}/pipelines/${p.head_pipeline.id}/jobs?per_page=100`);
    return jobs.map((j) => ({ name: j.name, is: end(j.status, j.allow_failure), url: j.web_url }));
  }

  return {
    say: host,
    refuses: false,
    ownReviews: true,
    web: (repo, n) => `https://${host}/${pathOf(repo)}/-/${n < 0 ? 'merge_requests' : 'issues'}/${Math.abs(n)}`,
    whoAmI: async (token) => (await json<User>(token, '/user')).username,
    repos: async (token) =>
      (await every<{ path_with_namespace: string; name: string; description?: string | null; topics?: string[]; last_activity_at?: string }>(token, '/projects?membership=true&archived=false&with_issues_enabled=true&simple=true&order_by=last_activity_at&per_page=100')).map((p) => ({
        full: `${host}/${p.path_with_namespace}`, owner: `${host}/${p.path_with_namespace.split('/').slice(0, -1).join('/')}`, name: p.name, about: { text: p.description ?? '', topics: p.topics ?? [], changed: p.last_activity_at ? iso(p.last_activity_at) : '' },
      })),
    folder: async (token, repo, path) => (await json<{ name: string }[]>(token, `${project(repo)}/repository/tree?per_page=100&path=${encodeURIComponent(path)}`)).map((f) => f.name),
    file: async (token, repo, path) => (await json<{ content: string }>(token, `${project(repo)}/repository/files/${encodeURIComponent(path)}?ref=HEAD`)).content,
    issues,
    issue,
    comments: async (token, repo, n) => (await every<Note>(token, `${at(repo, n)}/notes?sort=asc&order_by=created_at&per_page=100`)).filter((x) => !x.system).map((x) => commentOf(repo, x)),
    addComment: async (token, repo, n, body) => void (await ask(token, 'POST', `${at(repo, n)}/notes`, { body })),
    addIssue: async (token, repo, title, body) => issueOf(repo, (await (await ask(token, 'POST', `${project(repo)}/issues`, { title, description: body })).json()) as RawIssue, false),
    setOpen: async (token, repo, n, open) => {
      if ((await issue(token, repo, n)).open !== open) await ask(token, 'PUT', at(repo, n), { state_event: open ? 'reopen' : 'close' });
      return issue(token, repo, n);
    },
    choices: async (token, repo) => ({
      labels: (await every<Label>(token, `${project(repo)}/labels?per_page=100`)).map((l) => ({ name: l.name, color: l.color.replace('#', '') })),
      people: (await every<User>(token, `${project(repo)}/members/all?per_page=100`)).map((u) => u.username),
      at: new Date().toISOString(),
    }),
    // one request does it all: a change is there whole, or not at all
    edit: async (token, repo, n, e: Edit) => {
      const now = await raw(token, repo, n);
      if (e.title && now.title !== e.title.to && now.title !== e.title.was) throw new Moved(now.title);
      const body: Record<string, unknown> = {};
      if (e.title) body.title = e.title.to;
      if (e.ticks) body.description = ticked(now.description ?? '', html(repo, now.description), repo, e.ticks);
      if (e.labels?.add.length) body.add_labels = e.labels.add.map((l) => l.name).join(',');
      if (e.labels?.drop.length) body.remove_labels = e.labels.drop.join(',');
      if (e.people) {
        // the new ones first: a free GitLab keeps one person alone
        const ids = (now.assignees ?? []).filter((a) => !e.people!.drop.includes(a.username)).map((a) => a.id);
        for (const p of e.people.add) {
          const u = (await json<User[]>(token, `/users?username=${encodeURIComponent(p)}`))[0];
          if (u) ids.unshift(u.id);
        }
        body.assignee_ids = ids.length ? [...new Set(ids)] : [0]; // 0: nobody
      }
      await ask(token, 'PUT', at(repo, n), body);
      return issue(token, repo, n);
    },
    commentThere: async (token, repo, n, login, body, since) =>
      (await json<Note[]>(token, `${at(repo, n)}/notes?sort=desc&order_by=created_at&per_page=100`)).some((x) => x.author?.username === login && iso(x.created_at) >= since && same(x.body, body)),
    issueThere: async (token, repo, login, title, body, since) =>
      (await json<RawIssue[]>(token, `${project(repo)}/issues?scope=all&per_page=100&author_username=${encodeURIComponent(login)}&created_after=${encodeURIComponent(since)}`)).find((i) => i.title === title.trim() && same(i.description, body))?.iid,
    pull: async (token, repo, n) => {
      const p = await raw(token, repo, n);
      const [diffs, approvals, ran] = await Promise.all([
        every<Diff>(token, `${at(repo, n)}/diffs?per_page=100`),
        json<{ approved_by: { user: User }[] }>(token, `${at(repo, n)}/approvals`).catch((e: unknown) => {
          if (!about(e)) throw e;
          return { approved_by: [] };
        }),
        checks(token, p).then((c) => ({ c, no: undefined }), (e: unknown) => {
          if (!about(e)) throw e;
          return { c: [] as Check[], no: e.message };
        }),
      ]);
      const files = diffs.map((d): Changed => {
        const l = d.diff.split('\n');
        return { name: d.new_path, was: d.renamed_file ? d.old_path : undefined, how: d.new_file ? 'added' : d.deleted_file ? 'removed' : d.renamed_file ? 'renamed' : 'modified', add: l.filter((x) => x.startsWith('+')).length, cut: l.filter((x) => x.startsWith('-')).length, patch: d.diff.replace(/\n$/, '') };
      });
      return {
        key: keyOf(repo, n), at: new Date().toISOString(), sha: p.sha, author: p.author?.username ?? 'ghost', from: p.source_branch, into: p.target_branch,
        is: p.state === 'merged' ? 'merged' : p.state === 'closed' ? 'closed' : p.draft ? 'draft' : 'open', conflicts: p.has_conflicts,
        add: files.reduce((s, f) => s + f.add, 0), cut: files.reduce((s, f) => s + f.cut, 0), count: files.length, files,
        // GitLab names who approves now, not the commit: a project can take approvals back at a push
        reviews: approvals.approved_by.map((a) => ({ author: a.user.username, is: 'approved' as const, sha: p.sha, html: '', at: '' })), checks: ran.c, noChecks: ran.no,
      };
    },
    // GitLab itself refuses a yes for another commit than sha
    review: async (token, repo, n, sha, say, body, notes) => {
      if (say === 'yes') await ask(token, 'POST', `${at(repo, n)}/approve`, { sha }).catch((e: unknown) => {
        if (e instanceof Refused && e.status === 409) throw new Refused(409, 'The changes moved since you read them. Read them again.');
        throw e;
      });
      // the notes on lines go as one text: GitLab wants three commits for each, and lines counted in both files
      const all = [body.trim(), ...notes.map((x) => `\`${x.path}:${x.line}\`${x.old ? ' (taken out)' : ''}: ${x.text}`)].filter(Boolean).join('\n\n');
      if (all) await ask(token, 'POST', `${at(repo, n)}/notes`, { body: all });
    },
    ways: async () => ['merge'], // the project's settings say how
    merge: async (token, repo, n, read) => {
      const p = await raw(token, repo, n);
      if (p.sha !== read.sha || p.target_branch !== read.into) throw new Refused(409, 'The changes moved since you read them. Read them again.');
      if (p.user?.can_merge === false) throw new Refused(403, `You may not merge into ${p.target_branch}.`);
      await ask(token, 'PUT', `${at(repo, n)}/merge`, { sha: read.sha }).catch((e: unknown) => {
        if (!(e instanceof Refused)) throw e;
        if (e.status === 401) throw new Refused(403, `You may not merge into ${p.target_branch}.`); // GitLab's answer for that, too
        if (e.status === 405 || e.status === 422) throw new Refused(e.status, 'GitLab can’t merge it yet: its checks, its rules or a conflict stand in the way.');
        if (e.status === 409) throw new Refused(409, 'The changes moved since you read them. Read them again.');
        throw e;
      });
    },
    asked: async (token, login) => (await every<RawIssue>(token, `/merge_requests?scope=all&state=opened&reviewer_username=${encodeURIComponent(login)}&per_page=100`)).flatMap((m) => {
      const [path] = (m.references?.full ?? '').split('!');
      return path ? [keyOf(`${host}/${path}`, -m.iid)] : [];
    }),
  };
}
// GitLab may answer with its own time zone; the page compares times as texts
const iso = (t: string) => new Date(t).toISOString();
