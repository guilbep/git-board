// Pocket's state: what is on the phone, brought up to date with GitHub when
// there is a network, and what waits to be sent.
import { computed, ref, shallowRef, triggerRef, watch } from 'vue';
import { agent } from './agent.ts';
import { all, clear, one, write, type Change } from './db.ts';
import { Moved, Offline, Refused, about } from './asking.ts';
import { forgeAt, forgeOf, hostOfLogin } from './forges.ts';
import { end, finish, renew, type Session } from './oauth.ts';
import { added, forgetHosts, hostIn, hostOf, hosts, keepHosts } from './hosts.ts';
import { go } from './route.ts';
import { factsOf, kindOf, type Facts, type Kind, type Later } from './now.ts';
import { edited, keyOf, sayNumber, type Choices, type Edit, type Issue, type Login, type Note, type Pull, type Say, type Way, type Repo, type Talk, type Waiting } from './types.ts';

export const ready = ref(false);
export const whole = ref(false); // every issue is in memory: before, those that are about you
export const broken = ref(''); // the browser keeps nothing: said in place of all
export const logins = ref<Login[]>([]);
export const repos = shallowRef(new Map<string, Repo>());
export const issues = shallowRef(new Map<string, Issue>());
export const waiting = ref<Waiting[]>([]);
export const online = ref(navigator.onLine);
export const busy = ref('');
// as far as the reading is: “Reading 3 of 42”
export const readPart = computed(() => {
  const [n, of] = busy.value.match(/\d+/g) ?? [];
  return of ? Number(n) / Number(of) : 0;
});
export const problem = ref('');
export const updated = ref(''); // when all was last read
export const asked = ref(new Set<string>()); // the pull requests that wait for your review
export const facts = shallowRef(new Map<string, Facts>()); // what the last readings said of an issue (now.ts)
export const later = shallowRef(new Map<string, Later>()); // put off, on this phone alone
export const pins = ref<string[]>([]); // the repositories one press away, the first pinned first
export const hidden = ref<string[]>([]); // those that this phone does not read nor show
const seen = shallowRef(new Map<string, string>()); // an issue, and its last change that you saw
const seenFrom = ref(''); // all before is seen
export const kept = ref(false); // the browser promised to keep the data

export const refusedLogin = ref(''); // why the login that was tried did not work

const loginOf = (repo: string) => logins.value.find((l) => l.login === repos.value.get(repo)?.login);
const keepLogins = () => write([{ store: 'kv', key: 'logins', value: logins.value.map((l) => ({ ...l })) }]);
// fresh is a login's token, renewed when it is about to end. A renewal works
// once: one tab at a time does it, and looks first whether another one did
export async function fresh(l: Login): Promise<string> {
  const ends = () => !!l.renew && l.until! - Date.now() < 300_000;
  if (!ends()) return l.token;
  const again = async () => {
    const other = (await one<Login[]>('kv', 'logins'))?.find((x) => x.login === l.login);
    if (other?.renew) Object.assign(l, other);
    if (ends()) {
      Object.assign(l, await renew(hostOfLogin(l), l as Session));
      await keepLogins();
    }
    return l.token;
  };
  return navigator.locks ? navigator.locks.request('git-board-pocket login', again) : again();
}
export async function tokenOf(repo: string): Promise<string> {
  const l = loginOf(repo);
  if (!l) throw new Offline('No token here reads this repository.');
  return fresh(l);
}

export async function start(): Promise<void> {
  const at = location.hash; // before anything can be pressed
  try {
    // what the first page shows, in one small record; every issue after it
    const [ls, rs, ws, read, about, fs, ps, first, pinned, hid, eyes, eyesFrom] = await Promise.all([one<Login[]>('kv', 'logins'), all<Repo>('repos'), all<Waiting>('waiting'), one<string>('kv', 'updated'),
      one<string[]>('kv', 'asked'), one<[string, Facts][]>('kv', 'facts'), one<[string, Later][]>('kv', 'later'), one<Issue[]>('kv', 'first'),
      one<string[]>('kv', 'pins'), one<string[]>('kv', 'hidden'), one<[string, string][]>('kv', 'seen'), one<string>('kv', 'seenFrom')]);
    seen.value = new Map(eyes);
    seenFrom.value = eyesFrom ?? '';
    pins.value = pinned ?? [];
    hidden.value = hid ?? [];
    logins.value = ls ?? [];
    // a login whose address is no more in the list: it comes back into it
    const lost = logins.value.map(hostOfLogin).filter((h) => !hosts.includes(h) && hostIn(h) === h);
    if (lost.length) return keepHosts([...added, ...lost]);
    repos.value = new Map(rs.map((r) => [r.full, r]));
    waiting.value = ws.sort((a, b) => (a.at < b.at ? -1 : 1));
    updated.value = read ?? '';
    asked.value = new Set(about);
    facts.value = new Map(fs);
    later.value = new Map(ps);
    issues.value = new Map(first?.map((i) => [i.key, i]));
    ready.value = true;
    await new Promise((r) => setTimeout(r, 40)); // that shows before the rest is taken in
    issues.value = new Map((await all<Issue>('issues')).map((i) => [i.key, i]));
    whole.value = true;
    if (!seenFrom.value && updated.value) await lookAll();
    watch(yourList, keepFirst, { immediate: true });
    if (waiting.value.some((w) => w.after)) setTimeout(soon, UNDO); // it closed before they went
  } catch {
    broken.value = 'This browser keeps no data for this page, so nothing would work offline. A private window does that.';
  }
  ready.value = true;
  addEventListener('online', () => ((online.value = true), soon()));
  addEventListener('offline', () => (online.value = false));
  document.addEventListener('visibilitychange', () => document.hidden || void refresh(60_000));
  kept.value = (await navigator.storage?.persisted?.().catch(() => false)) ?? false;
  try {
    const back = await finish();
    if (back) {
      await addLogin(back.host, back.session.token, back.session);
      if (location.hash === at) go('#/'); // a person who went on meanwhile stays there
      return; // addLogin reads all
    }
  } catch (e) {
    refusedLogin.value = e instanceof Error ? e.message : String(e);
    go('#/settings');
  }
  void refresh();
}

export async function addLogin(host: string, token: string, session?: Session): Promise<void> {
  const t = token.trim();
  const login = await forgeAt(host).whoAmI(t);
  // a fine-grained token is for one owner: two of one person stand beside each other
  // GitLab's is for all of a person's projects: the new one takes the old one's place
  const said = host === 'github.com' ? login : `${login} (${host})`;
  const known = logins.value.filter((l) => l.token !== t && (host === 'github.com' ? !session || l.until === undefined || nameOf(l.login) !== login || hostOfLogin(l) !== host : l.login !== said));
  let name = said;
  for (let n = 2; known.some((l) => l.login === name); n++) name = `${said} (${n})`;
  logins.value = [...known, { token: t, login: name, host, renew: session?.renew, until: session?.until }];
  await keepLogins();
  refusedLogin.value = '';
  kept.value = (await navigator.storage?.persist?.().catch(() => false)) ?? false;
  soon();
}
export const nameOf = (login: string) => login.split(' ')[0]!;
// isMe: a name is yours on one forge, and may be another person's on the next
export const isMe = (repo: string, name: string) => logins.value.some((l) => nameOf(l.login) === name && hostOfLogin(l) === hostOf(repo));

// leave logs out of one of several: what another one reads stays
export async function leave(l: Login): Promise<void> {
  logins.value = logins.value.filter((x) => x.login !== l.login);
  await keepLogins();
  if (l.until !== undefined) await end(hostOfLogin(l), l as Session);
  soon();
}
export const waitsFor = (l: Login) => waiting.value.filter((w) => loginOf(w.repo)?.login === l.login).length;

export async function forget(): Promise<void> {
  await Promise.all(logins.value.filter((l) => l.until !== undefined).map((l) => end(hostOfLogin(l), l as Session)));
  await clear();
  forgetHosts();
  await caches?.delete('pocket-faces').catch(() => false);
  location.hash = '';
  location.reload();
}

// one tab at a time talks to GitHub: two would send a comment twice
const alone = <T>(f: () => Promise<T>): Promise<T | undefined> =>
  navigator.locks ? (navigator.locks.request('git-board-pocket', { ifAvailable: true }, (l) => (l ? f() : undefined)) as Promise<T | undefined>) : f();

// the logins that got no answer, or a no to all, in this run, and why: the
// others go on without them
const down = new Map<string, string>();
const isDown = (repo: string) => down.has(repos.value.get(repo)?.login ?? '');
function fails(login: string, e: unknown): void {
  if (!(e instanceof Offline) && !(e instanceof Refused)) throw e;
  down.set(login, e.message);
}

let last = 0;
let running: Promise<void> | null = null;
// refresh sends what waits, then reads what changed. notWithin: not again this soon
export function refresh(notWithin = 0): Promise<void> {
  if (!whole.value) return Promise.resolve(); // start reads once all is in memory
  if (running || !logins.value.length || Date.now() - last < notWithin) return running ?? Promise.resolve();
  clearTimeout(retry);
  let complete = false;
  running = alone(async () => {
    problem.value = '';
    down.clear();
    try {
      busy.value = 'Sending';
      await send();
      busy.value = 'Reading';
      await readAsked(); // not beside the reading: a renewed login ends the one before it
      await read();
      problem.value = [...new Set(down.values())].join(' ');
      complete = !down.size;
      if (complete) last = Date.now();
    } catch (e) {
      problem.value = e instanceof Error ? e.message : String(e);
    }
  }).then(() => {
    busy.value = '';
    running = null;
    pause = complete ? 10_000 : Math.min(pause * 2, 300_000);
    if (again) {
      again = false;
      void refresh();
    } else if (!complete && online.value && waiting.value.some((w) => !w.error)) {
      // a phone says that it is online before it is, or another tab is at it
      retry = window.setTimeout(() => void refresh(), pause / 2);
    }
  });
  return running;
}
let pause = 10_000;
let retry = 0;
let again = false;
// soon is now, or right after the try that runs: that one may be past what is new
function soon(): void {
  if (running) again = true;
  else void refresh();
}

async function read(): Promise<void> {
  const seen = new Map<string, Repo>();
  for (const l of logins.value) {
    const theirs = down.has(l.login) ? [] : await fresh(l).then((t) => forgeAt(hostOfLogin(l)).repos(t)).catch((e: unknown) => (fails(l.login, e), []));
    if (down.has(l.login)) for (const r of repos.value.values()) if (r.login === l.login) seen.set(r.full, r); // as they were
    for (const r of theirs) {
      if (!seen.has(r.full)) seen.set(r.full, { ...r, login: l.login, since: repos.value.get(r.full)?.since ?? '' });
    }
  }
  // a repository that the token shows no more goes, and its issues with it.
  // What waits for it stays in the list, and says why it is not sent
  const gone = [...repos.value.keys()].filter((k) => !seen.has(k));
  const drop: Change[] = gone.map((key) => ({ store: 'repos', key }));
  for (const i of issues.value.values()) if (gone.includes(i.repo)) drop.push({ store: 'issues', key: i.key }, { store: 'talks', key: i.key }, { store: 'kv', key: `pull ${i.key}` });
  await write([...drop, ...[...seen.values()].map((r): Change => ({ store: 'repos', key: r.full, value: r }))]);
  for (const c of drop) if (c.store === 'issues') issues.value.delete(c.key);
  repos.value = seen;
  if (drop.length) triggerRef(issues);

  // ponytail: a request a repository, ten at a time: fine to some hundreds;
  // GitHub's search across an organisation past that
  // first the repositories where something is yours: Now is right long before the rest is
  const read = [...seen.values()].filter((r) => !hidden.value.includes(r.full));
  const mine = new Set([...yourList.value.map((x) => x.i.repo), ...pins.value]);
  let done = 0;
  const each = async (queue: Repo[]) => {
    const worker = async () => {
      for (let r = queue.shift(); r; r = queue.shift()) {
        await readRepo(r);
        busy.value = `Reading ${++done} of ${read.length}`;
      }
    };
    const ends = await Promise.allSettled(Array.from({ length: 10 }, worker));
    for (const e of ends) if (e.status === 'rejected') throw e.reason;
  };
  if (mine.size) {
    await each(read.filter((r) => mine.has(r.full)));
    await readAhead();
  }
  await each(read.filter((r) => !mine.has(r.full)));
  triggerRef(repos);
  await readAhead();
  if (down.size) return; // not all of it: the time shown stays the last whole reading
  updated.value = new Date().toISOString();
  await write([{ store: 'kv', key: 'updated', value: updated.value }]);
  if (!seenFrom.value) await lookAll(); // the first reading: nothing of it is new
}

async function readRepo(r: Repo): Promise<void> {
  if (!loginOf(r.full) || isDown(r.full)) return;
  // from a little before this reading: a phone's clock may be ahead, and what
  // changes meanwhile comes the next time
  const began = new Date(Date.now() - 600_000).toISOString();
  const kept = JSON.stringify(r);
  try {
    let came = false;
    for await (const page of forgeOf(r.full).issues(await tokenOf(r.full), r.full, r.since)) {
      came ||= page.length > 0;
      const other = page.filter((i) => JSON.stringify(i) !== JSON.stringify(issues.value.get(i.key)));
      if (!other.length) continue;
      await write(other.map((i): Change => ({ store: 'issues', key: i.key, value: i })));
      for (const i of other) issues.value.set(i.key, i);
      triggerRef(issues);
    }
    // with nothing new the next question is the same, to the letter: a forge
    // answers that one with a word, and GitHub does not count it
    if (came || !r.since) r.since = began;
    delete r.error;
  } catch (e) {
    if (!about(e)) return fails(r.login, e);
    r.error = e.message;
  }
  if (JSON.stringify(r) !== kept) await write([{ store: 'repos', key: r.full, value: { ...r } }]);
}

// yours are the open issues that are about you: your review is asked, they are
// assigned to you, or you opened them
// the issues of the repositories that are not hidden
const shown = computed(() => {
  const all = [...issues.value.values()];
  const not = new Set(hidden.value);
  return not.size ? all.filter((i) => !not.has(i.repo)) : all;
});
export const yours = computed(() => shown.value.filter((i) => i.open && (asked.value.has(i.key) || i.assignees.some((a) => isMe(i.repo, a)) || isMe(i.repo, i.author))).sort((a, b) => Number(asked.value.has(b.key)) - Number(asked.value.has(a.key)) || latest(a, b)));
// all the issues as they will be once what waits is sent
export const here = computed(() => {
  const all = shown.value;
  const touched = new Set(waiting.value.flatMap((w) => (w.kind === 'edit' || w.kind === 'state' ? [keyOf(w.repo, w.number)] : [])));
  return touched.size ? all.map((i) => (touched.has(i.key) ? asHere(i) : i)) : all;
});
export const clock = ref(new Date().toISOString()); // moves by the minute: later ends
setInterval(() => (clock.value = new Date().toISOString()), 60_000);
export const kindHere = (i: Issue): Kind | 'later' | undefined =>
  kindOf(i, { asked: asked.value.has(i.key), me: (n) => isMe(i.repo, n), facts: facts.value.get(i.key), later: later.value.get(i.key), now: clock.value, agent: agent.value, answers: waiting.value.some((w) => w.kind === 'comment' && w.repo === i.repo && w.number === i.number) });
// what is about you, the first to do first
const order: (Kind | 'later')[] = ['read', 'merge', 'repair', 'answer', 'do', 'going', 'later'];
export const yourList = computed(() => here.value.flatMap((i) => {
  const kind = kindHere(i);
  return kind ? [{ i, kind }] : [];
}).sort((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind) || latest(a.i, b.i)));
export const waits = computed(() => yourList.value.filter((x) => x.kind !== 'going' && x.kind !== 'later'));

// what is about you, closed or not, and changed since you looked
export const unseen = computed(() => new Set(seenFrom.value ? here.value.filter((i) => i.updated > seenFrom.value && i.updated > (seen.value.get(i.key) ?? '') &&
  (asked.value.has(i.key) || i.assignees.some((a) => isMe(i.repo, a)) || isMe(i.repo, i.author)) && !(facts.value.get(i.key)?.last && isMe(i.repo, facts.value.get(i.key)!.last!))).map((i) => i.key) : []));
// the news: what waits for you is above them already
export const news = computed(() => {
  const above = new Set(yourList.value.filter((x) => x.kind !== 'going').map((x) => x.i.key));
  return here.value.filter((i) => unseen.value.has(i.key) && !above.has(i.key)).sort(latest);
});
export async function look(key: string): Promise<void> {
  const at = issues.value.get(key)?.updated;
  if (!at || (seen.value.get(key) ?? '') >= at) return;
  seen.value = new Map(seen.value).set(key, at);
  await write([{ store: 'kv', key: 'seen', value: [...seen.value].filter(([, t]) => t > seenFrom.value) }]);
}
// by the forges' own clock: the phone's may be ahead
export async function lookAll(): Promise<void> {
  seenFrom.value = [...issues.value.values()].reduce((m, i) => (i.updated > m ? i.updated : m), seenFrom.value || '1');
  await write([{ store: 'kv', key: 'seenFrom', value: seenFrom.value }]);
}

// what is open in each repository, and what waits for you there
export const counts = computed(() => {
  const by = new Map<string, { open: number; waits: number }>();
  const at = (repo: string) => by.get(repo) ?? by.set(repo, { open: 0, waits: 0 }).get(repo)!;
  for (const i of issues.value.values()) if (i.open && !i.pull) at(i.repo).open++;
  for (const { i } of waits.value) at(i.repo).waits++;
  return by;
});

// pin and hide turn it on, or off
const turned = (list: string[], full: string) => (list.includes(full) ? list.filter((x) => x !== full) : [...list, full]);
export async function pin(full: string): Promise<void> {
  pins.value = turned(pins.value, full);
  await write([{ store: 'kv', key: 'pins', value: [...pins.value] }]);
}
export async function hide(full: string): Promise<void> {
  hidden.value = turned(hidden.value, full);
  if (pins.value.includes(full)) await pin(full);
  await write([{ store: 'kv', key: 'hidden', value: [...hidden.value] }]);
  if (!hidden.value.includes(full)) soon(); // what it missed
}

// the next opening shows these at once
let keeping = 0;
function keepFirst(): void {
  clearTimeout(keeping);
  keeping = window.setTimeout(() => void write([{ store: 'kv', key: 'first', value: yourList.value.slice(0, 100).flatMap(({ i }) => issues.value.get(i.key) ?? []) }]).catch(() => {}), 500);
}

export async function know(key: string, f: Facts): Promise<void> {
  facts.value = new Map(facts.value).set(key, { ...facts.value.get(key), ...f });
  await write([{ store: 'kv', key: 'facts', value: [...facts.value].filter(([k]) => issues.value.get(k)?.open) }]);
}
// off puts an issue off, or takes it back: no until
export async function off(key: string, l?: Later): Promise<void> {
  const m = new Map(later.value);
  if (l) m.set(key, l);
  else m.delete(key);
  later.value = m;
  await write([{ store: 'kv', key: 'later', value: [...m].filter(([, x]) => x.until > new Date().toISOString()) }]);
}
export const latest = (a: Issue, b: Issue) => (a.updated < b.updated ? 1 : -1);

// readAhead has the comments of your latest issues here before you open them:
// there may be no network then
async function readAsked(): Promise<void> {
  const wait: string[] = [];
  for (const l of logins.value.filter((x) => !down.has(x.login))) {
    await fresh(l).then((t) => forgeAt(hostOfLogin(l)).asked(t, nameOf(l.login))).then((k) => wait.push(...k), (e: unknown) => {
      if (!about(e)) fails(l.login, e);
    });
  }
  // what a forge that does not answer said before still holds
  asked.value = new Set([...wait, ...[...asked.value].filter((k) => isDown(k.split('#')[0]!))]);
}
async function readAhead(): Promise<void> {
  for (const i of yours.value.filter((x) => x.pull).slice(0, 20)) {
    if (isDown(i.repo)) continue;
    const p = await pullOf(i.key);
    // the checks end without a word on the pull request itself
    if (p && p.at >= i.updated && !p.checks.some((c) => c.is === 'running') && Date.now() - Date.parse(p.at) < 900_000) {
      if (facts.value.get(i.key)?.total === undefined) await know(i.key, factsOf(p));
      continue;
    }
    await readPull(i).catch((e: unknown) => {
      if (!about(e)) fails(repos.value.get(i.repo)!.login, e);
    });
  }
  // GitLab goes on asking who approved already
  for (const k of [...asked.value]) if ((await pullOf(k))?.reviews.some((r) => r.is === 'approved' && isMe(k, r.author))) asked.value.delete(k);
  asked.value = new Set(asked.value);
  await write([{ store: 'kv', key: 'asked', value: [...asked.value] }]);
  for (const i of yours.value.filter((x) => x.comments).slice(0, 50)) {
    if (isDown(i.repo)) continue;
    const t = await talk(i.key);
    if (t && t.at >= i.updated) {
      if (!facts.value.get(i.key)?.last) await know(i.key, { last: t.list.at(-1)?.author });
      continue;
    }
    await choicesOf(i.repo);
    await readTalk(i).catch((e: unknown) => {
      if (!about(e)) fails(repos.value.get(i.repo)!.login, e);
    });
  }
}

// asHere is an issue with what you changed and is not sent
export const asHere = (i: Issue): Issue => waiting.value.reduce((x, w) => (w.kind === 'new' || w.repo !== i.repo || w.number !== i.number ? x : w.kind === 'edit' ? edited(x, w) : w.kind === 'state' ? { ...x, open: w.open } : x), i);

// the labels and the people of a repository, read once a day at most: old, or
// none, when there is no network
export async function choicesOf(repo: string): Promise<Choices | undefined> {
  const key = `choices ${repo}`;
  const had = await one<Choices>('kv', key);
  if (!loginOf(repo) || (had && Date.now() - Date.parse(had.at) < 86_400_000)) return had;
  try {
    const now = await forgeOf(repo).choices(await tokenOf(repo), repo);
    await write([{ store: 'kv', key, value: now }]);
    return now;
  } catch {
    return had;
  }
}

export const pullOf = (key: string) => one<Pull>('kv', `pull ${key}`);
export async function readPull(i: Issue): Promise<Pull> {
  const token = await tokenOf(i.repo);
  const p = await forgeOf(i.repo).pull(token, i.repo, i.number);
  await write([{ store: 'kv', key: `pull ${i.key}`, value: p }]);
  await know(i.key, factsOf(p));
  return p;
}
// review goes at once or not at all: a yes that waits on a phone could reach
// changes that nobody read
export async function review(i: Issue, sha: string, say: Say, body: string, notes: Note[] = []): Promise<void> {
  const token = await tokenOf(i.repo);
  await forgeOf(i.repo).review(token, i.repo, i.number, sha, say, body, notes);
  asked.value.delete(i.key);
}

// merge too: at once or not at all, and what was read alone
export const waysOf = async (repo: string): Promise<Way[]> => forgeOf(repo).ways(await tokenOf(repo), repo);
export async function merge(i: Issue, read: Pull, way: Way): Promise<void> {
  await forgeOf(i.repo).merge(await tokenOf(i.repo), i.repo, i.number, read, way);
  asked.value.delete(i.key);
  await readTalk(i).catch(() => undefined); // it is closed now: the next reading says so too
  await look(i.key);
}

export const talk = (key: string) => one<Talk>('talks', key);
// readTalk reads an issue again with all its comments
export async function readTalk(i: Issue): Promise<Talk> {
  const token = await tokenOf(i.repo);
  const [now, list] = await Promise.all([forgeOf(i.repo).issue(token, i.repo, i.number), forgeOf(i.repo).comments(token, i.repo, i.number)]);
  const t: Talk = { key: i.key, list, at: new Date().toISOString() };
  await write([{ store: 'issues', key: now.key, value: now }, { store: 'talks', key: t.key, value: t }]);
  issues.value.set(now.key, now);
  triggerRef(issues);
  await know(i.key, { last: list.at(-1)?.author });
  return t;
}

export type Fresh<T> = T extends Waiting ? Omit<T, 'id' | 'at' | 'after' | 'tried' | 'error'> : never;
// put keeps what a person wrote, on the disk before anything else, then sends
// undo: it stays on the phone for some seconds, to be taken back
export const UNDO = 6000;
export async function put(w: Fresh<Waiting>, undo = false): Promise<string> {
  const item = { ...w, id: crypto.randomUUID(), at: new Date().toISOString(), ...(undo ? { after: Date.now() + UNDO } : {}) } as Waiting;
  await write([{ store: 'waiting', key: item.id, value: plain(item) }]);
  if (!waiting.value.some((x) => x.id === item.id)) waiting.value.push(item);
  if (undo) setTimeout(soon, UNDO + 50);
  else soon();
  return item.id;
}
export async function take(id: string): Promise<void> {
  await write([{ store: 'waiting', key: id }]);
  waiting.value = waiting.value.filter((w) => w.id !== id);
}
export const sending = ref(''); // the one on its way: not to be taken back

async function send(): Promise<void> {
  // what the phone wrote, in the order it was written. A refusal is said and
  // stops nothing else; no answer stops what is for that forge, until the next time
  // as the disk has it: another tab may have sent some, or written more,
  // since this page looked. What is written here meanwhile stays
  const known = new Set(waiting.value.map((w) => w.id));
  const disk = await all<Waiting>('waiting');
  const written = waiting.value.filter((w) => !known.has(w.id) && !disk.some((d) => d.id === w.id));
  waiting.value = [...disk, ...written].sort((a, b) => (a.at < b.at ? -1 : 1));
  for (const w of [...waiting.value]) {
    if (!waiting.value.some((x) => x.id === w.id)) continue; // taken back meanwhile
    if (w.after && w.after > Date.now()) continue; // it can still be undone
    const l = loginOf(w.repo);
    if (l && down.has(l.login)) continue; // the next time
    if (!l) {
      w.error = 'No token here reads this repository.';
      await write([{ store: 'waiting', key: w.id, value: plain(w) }]);
      continue;
    }
    sending.value = w.id;
    try {
      const token = await fresh(l);
      const before = w.tried;
      w.tried ??= new Date(Date.now() - 60_000).toISOString();
      delete w.error;
      await write([{ store: 'waiting', key: w.id, value: plain(w) }]);
      const now = await sendOne(w, token, nameOf(l.login), before);
      await write([{ store: 'issues', key: now.key, value: now }, { store: 'waiting', key: w.id }]);
      issues.value.set(now.key, now);
      triggerRef(issues);
      if (w.kind === 'comment') await know(now.key, { last: nameOf(l.login) });
      waiting.value = waiting.value.filter((x) => x.id !== w.id);
      await look(now.key); // your own words are no news
      sent.value++;
    } catch (e) {
      if (!about(e)) {
        fails(l.login, e);
        continue;
      }
      w.error = e.message;
      if (e instanceof Moved && w.kind === 'edit' && w.title) w.title = { ...w.title, theirs: e.theirs };
      waiting.value = [...waiting.value];
      await write([{ store: 'waiting', key: w.id, value: plain(w) }]);
    } finally {
      sending.value = '';
    }
  }
}
export const sent = ref(0); // counts: an open issue reads its comments again

// before: when it was first tried, and got no answer: it may be there already
async function sendOne(w: Waiting, token: string, login: string, before: string | undefined): Promise<Issue> {
  if (w.kind === 'state') return forgeOf(w.repo).setOpen(token, w.repo, w.number, w.open);
  if (w.kind === 'edit') return forgeOf(w.repo).edit(token, w.repo, w.number, w);
  if (w.kind === 'new') {
    const n = before ? await forgeOf(w.repo).issueThere(token, w.repo, login, w.title, w.body, before) : undefined;
    return n ? forgeOf(w.repo).issue(token, w.repo, n) : forgeOf(w.repo).addIssue(token, w.repo, w.title.trim(), w.body);
  }
  if (!before || !(await forgeOf(w.repo).commentThere(token, w.repo, w.number, login, w.body, before))) await forgeOf(w.repo).addComment(token, w.repo, w.number, w.body);
  return forgeOf(w.repo).issue(token, w.repo, w.number);
}

// insist replaces their title with yours, now that you saw it
export async function insist(id: string): Promise<void> {
  const w = waiting.value.find((x) => x.id === id);
  if (w?.kind !== 'edit' || !w.title?.theirs) return;
  w.title = { to: w.title.to, was: w.title.theirs };
  delete w.error;
  await write([{ store: 'waiting', key: id, value: plain(w) }]);
  void refresh();
}
// the disk takes no Vue proxy, inside another object neither
const plain = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;

export function sayEdit(w: Edit): string {
  const list = (n: string[]) => n.join(', ');
  return [
    w.title && `Title: ${w.title.to}`,
    w.labels?.add.length && `Add ${list(w.labels.add.map((l) => l.name))}`,
    w.labels?.drop.length && `Take off ${list(w.labels.drop)}`,
    w.people?.add.length && `Give it to ${list(w.people.add)}`,
    ...(w.ticks ?? []).map((t) => `${t.on ? 'Tick' : 'Untick'} “${t.say}”`),
    w.people?.drop.length && `Take it from ${list(w.people.drop)}`,
  ].filter(Boolean).join('\n');
}

// copy is what waits, as a file a person can keep
export async function saveCopy(): Promise<void> {
  const say = (w: Waiting) =>
    w.kind === 'new' ? `# New issue in ${w.repo}: ${w.title}\n\n${w.body}\n` : w.kind === 'comment' ? `# Comment on ${w.repo}${sayNumber(w.number)}\n\n${w.body}\n` : w.kind === 'edit' ? `# Change ${w.repo}${sayNumber(w.number)}\n\n${sayEdit(w)}\n` : `# ${w.open ? 'Open' : 'Close'} ${w.repo}${sayNumber(w.number)}\n`;
  const file = new File([waiting.value.map(say).join('\n---\n\n')], 'git-board-not-sent.md', { type: 'text/markdown' });
  if (navigator.canShare?.({ files: [file] })) {
    await navigator.share({ files: [file] }).catch(() => {}); // closed without a choice
    return;
  }
  const a = document.createElement('a');
  a.href = URL.createObjectURL(file);
  a.download = file.name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 60_000);
}
