// What of GitHub's news a person is told: what waits for them, and nothing
// that they did themselves.
export interface Note { title: string; body: string; tag: string; url: string } // url: the page's, #/i/…
export interface News { to: string; id?: number | undefined; note: Note } // to: a login, in small letters; id: GitHub's number of the person, when it says it

interface Person { login: string; id: number }
interface Thing { number: number; title: string; body?: string | null; user: Person | null; assignees?: Person[]; pull_request?: unknown }
export interface Event {
  action?: string; sender: Person; repository?: { id: number; full_name: string };
  issue?: Thing; pull_request?: Thing; comment?: { body: string }; review?: { state: string; body: string | null };
  assignee?: Person | null; requested_reviewer?: Person;
  check_suite?: { conclusion: string | null; head_branch: string | null; pull_requests: { number: number }[] };
}

const small = (s: string) => s.toLowerCase();
// the people a text names, not those in its code, and no team
export function named(body: string | null | undefined): string[] {
  const words = (body ?? '').replace(/```[\s\S]*?(```|$)/g, ' ').replace(/`[^`\n]*`/g, ' ').replace(/^>.*$/gm, ' ');
  return [...new Set([...words.matchAll(/(?<![\w/@.-])@([a-z\d](?:[a-z\d-]{0,38}))(?![\w/-])/gi)].map((m) => small(m[1]!)))].slice(0, 10);
}
const short = (s: string, n: number) => {
  const line = s.replace(/\s+/g, ' ').trim();
  return line.length > n ? `${line.slice(0, n - 1).trimEnd()}…` : line;
};

export function news(kind: string, e: Event): News[] {
  const repo = e.repository;
  if (!repo) return [];
  const by = e.sender.login;
  const it = e.issue ?? e.pull_request;
  const out = new Map<string, News>();
  const add = (to: Person | string | null | undefined, title: string, body: string, number: number) => {
    if (!to) return;
    const login = small(typeof to === 'string' ? to : to.login);
    if (login === small(by) || out.has(login)) return; // the first reason is the best one
    out.set(login, { to: login, id: typeof to === 'string' ? undefined : to.id, note: { title: short(title, 120), body: short(body, 300), tag: `${repo.full_name}#${number}`, url: `#/i/${encodeURIComponent(repo.full_name)}/${number}` } });
  };

  if (kind === 'check_suite' && e.check_suite && e.action === 'completed') {
    // told to who pushed: that is the sender, and it is no act of theirs
    const s = e.check_suite;
    const n = s.pull_requests[0]?.number;
    if (!n || !['failure', 'timed_out', 'startup_failure'].includes(s.conclusion ?? '')) return [];
    const to = small(by);
    return [{ to, id: e.sender.id, note: { title: `Checks failed on #${n}`, body: short(`${repo.full_name}, ${s.head_branch ?? ''}`, 300), tag: `${repo.full_name}#${n} checks`, url: `#/i/${encodeURIComponent(repo.full_name)}/${n}` } }];
  }
  if (!it) return [];
  const where = `${repo.full_name}#${it.number}: ${it.title}`;
  const mention = (body: string | null | undefined) => {
    for (const p of named(body)) add(p, `${by} mentions you`, `${where}\n${body}`, it.number);
  };
  switch (`${kind}.${e.action}`) {
    case 'issues.assigned':
    case 'pull_request.assigned':
      add(e.assignee, `${by} gives you ${e.pull_request ? 'a pull request' : 'an issue'}`, where, it.number);
      break;
    case 'pull_request.review_requested':
      add(e.requested_reviewer, `${by} asks for your review`, where, it.number);
      break;
    case 'issues.opened':
    case 'pull_request.opened':
      mention(it.body);
      break;
    case 'issue_comment.created':
      mention(e.comment?.body);
      for (const p of [it.user, ...(it.assignees ?? [])]) add(p, `${by} commented`, `${where}\n${e.comment?.body ?? ''}`, it.number);
      break;
    case 'pull_request_review.submitted': {
      const how = { approved: 'approved', changes_requested: 'asks for changes' }[e.review?.state ?? ''];
      if (how) add(it.user, `${by} ${how}`, `${where}\n${e.review?.body ?? ''}`, it.number);
      else if (e.review?.body) add(it.user, `${by} commented`, `${where}\n${e.review.body}`, it.number);
      mention(e.review?.body);
      break;
    }
  }
  return [...out.values()].slice(0, 20);
}
