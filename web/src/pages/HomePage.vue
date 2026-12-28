<!-- Home (git board home, docs/guide/home.md): what waits in all the
     repositories of a folder, on a server of its own (surface/http/home.go)
     and so without the board's header, router and events. A folder of it is
     the same page with fewer rows: #/gitlab.epfl.ch/lab-a. It is read
     again every 10 s while it is seen. Opening an issue goes to that
     repository's own board. -->
<template>
  <header class="epfl-header home-header" role="banner">
    <a class="epfl-logo" href="#/"><span class="logo-mark" role="img" aria-label="git-board" /></a>
    <span class="home-name">Home</span>
    <a class="home-library" href="/home/">Library</a>
    <form class="home-search" role="search" @submit.prevent="search">
      <input v-model="typed" class="epfl-input" type="search" :aria-label="folder ? `Search the issues of ${folder}` : 'Search the issues of all repositories'" placeholder="Search all issues" enterkeyhint="search" autocomplete="off" spellcheck="false" />
      <button type="submit" class="epfl-btn epfl-btn-secondary">Search</button>
    </form>
  </header>
  <main class="gb-page home">
    <nav v-if="crumbs.length || view.kind !== 'folder'" class="home-crumbs" aria-label="Folders">
      <a href="#/">All repositories</a>
      <template v-for="c in crumbs" :key="c.path">
        <span aria-hidden="true">/</span>
        <span v-if="c.path === folder" aria-current="page">{{ c.name }}</span>
        <a v-else :href="hrefOf(c.path)">{{ c.name }}</a>
      </template>
    </nav>
    <div v-else class="epfl-eyebrow">All repositories</div>
    <h1 ref="head" class="h3" tabindex="-1">{{ headline }}</h1>

    <p v-if="error" class="gb-error" role="alert">{{ error }}</p>
    <HomeSearch v-if="!out && view.kind === 'search'" :filter="view.name" />
    <HomeIssue v-else-if="!out && view.kind === 'issue'" :name="view.name" :opening="!!opening" @open="open" @loaded="loaded" />
    <template v-else-if="data">
      <template v-if="repos.length">
        <p class="gb-lead">
          In {{ plural(repos.length, 'repository', 'repositories') }}<template v-if="folder"> of {{ folder }}</template>, read from this computer, without pull requests.
        </p>
        <p id="home-opening" class="gb-hint home-note">
          Opening an issue or a repository starts its board: it may fetch from origin, and it writes in the repository’s .git/board.
        </p>
        <div class="home-bar">
          <span role="status">{{ status }}</span>
          <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="asked" @click="again">Read again</button>
        </div>

        <template v-for="w in waiting" :key="w.key">
          <section v-if="w.key !== 'news'" :aria-labelledby="`home-${w.key}`">
            <h2 :id="`home-${w.key}`" class="h5">{{ w.title }} <span class="home-n">{{ w.rows.length }}</span><button v-if="w.key === 'yours' && !news.length && fresh.length" type="button" class="gb-linkbtn home-all" @click="read(fresh)">Mark all as read</button></h2>
            <ul v-if="w.rows.length" class="home-rows">
              <li v-for="r in shown(w.key, w.rows)" :key="r.repository + r.id" :class="{ 'home-new': r.new }">
                <button type="button" class="home-row" aria-describedby="home-opening" :aria-busy="opening === r.repository + r.id" @click="open(r.repository, r.id)">
                  <span class="home-dot" :class="{ 'is-yours': r.yours }" aria-hidden="true" />
                  <span class="home-main">
                    <span class="home-title">{{ r.title }}</span>
                    <span class="home-asked">{{ sentence(r.what) }}</span>
                    <span v-if="r.new" class="home-asked"><span class="home-chip">New</span> {{ saysOf({ ...r.new, what: r.new.what.replace('new issue', 'opened') }) }}</span>
                    <span class="home-meta"><span class="home-mono">{{ r.address }}</span><span v-if="r.step" class="home-mono">{{ stepOf(r.step) }}</span></span>
                  </span>
                  <span class="gb-hint home-when">{{ opening === r.repository + r.id ? 'Opening…' : ago(r.since) }}</span>
                </button>
                <button v-if="r.new" type="button" class="gb-icon-btn" :aria-label="`Mark as read: ${r.title}`" title="Mark as read" @click="read([r.new])"><GbIcon name="check" /></button>
              </li>
            </ul>
            <button v-if="w.rows.length > shown(w.key, w.rows).length" type="button" class="gb-linkbtn home-more" @click="showAll(w.key, $event)">Show {{ w.rows.length - shown(w.key, w.rows).length }} more</button>
            <p v-if="!w.rows.length" class="gb-hint">{{ left ? 'Nothing so far.' : w.none }}</p>
          </section>

          <section v-else-if="news.length" aria-labelledby="home-news">
            <h2 id="home-news" class="h5">New for you <span class="home-n">{{ news.length }}</span><button type="button" class="gb-linkbtn home-all" @click="read([...fresh, ...news])">Mark all as read</button></h2>
            <ul class="home-rows">
              <li v-for="n in shown('news', news)" :key="n.repository + n.id" class="home-new">
                <a class="home-row" :href="issueHref(n)">
                  <GbIcon name="inbox" small />
                  <span class="home-main">
                    <span class="home-title">{{ n.title }}</span>
                    <span class="home-asked">{{ saysOf(n) }}</span>
                    <span class="home-meta"><span class="home-mono">{{ n.address }}</span></span>
                  </span>
                  <span class="gb-hint home-when">{{ ago(n.at) }}</span>
                </a>
                <button type="button" class="gb-icon-btn" :aria-label="`Mark as read: ${n.title}`" title="Mark as read" @click="read([n])"><GbIcon name="check" /></button>
              </li>
            </ul>
            <button v-if="news.length > shown('news', news).length" type="button" class="gb-linkbtn home-more" @click="showAll('news', $event)">Show {{ news.length - shown('news', news).length }} more</button>
          </section>
          <HomeForgeNews v-if="w.key === 'news'" :rows="onForges" :lists="lists" :says="saysOf" @read="read" />
        </template>

        <section v-if="work.length" aria-labelledby="home-work">
          <h2 id="home-work" class="h5">At work <span class="home-n">{{ work.length }}</span></h2>
          <ul class="home-rows">
            <li v-for="c in work" :key="c.dir">
              <button type="button" class="home-row" aria-describedby="home-opening" :aria-busy="opening === c.dir" @click="open(c.repository, c.id, c.dir)">
                <GbIcon name="branch" small />
                <span class="home-main">
                  <span class="home-title">{{ c.title || c.branch || 'A checkout on no branch' }}</span>
                  <span v-if="c.commit" class="home-asked">{{ c.commit.subject }}</span>
                  <span class="home-meta">
                    <span class="home-mono">{{ c.address || c.repository }}</span>
                    <span v-if="c.step" class="home-mono">{{ stepOf(c.step) }}</span>
                    <span v-if="c.agent" class="home-chip">Agent: {{ c.agent }}</span>
                    <span v-if="c.terminal" class="home-chip">Terminal open</span>
                  </span>
                </span>
                <span class="gb-hint home-when">{{ opening === c.dir ? 'Opening…' : c.commit ? ago(c.commit.at) : '' }}</span>
              </button>
            </li>
          </ul>
        </section>

        <HomeOrganizations v-if="!folder || organizations.length" :rows="organizations" :alone="data.alone" :job="data.job" @changed="load(true)" @failed="lost" />

        <section aria-labelledby="home-repos">
          <h2 id="home-repos" class="h5">Repositories <span class="home-n">{{ repos.length }}</span></h2>
          <div v-for="g in groups" :key="g.folder" class="home-group">
            <h3 v-if="g.folder && g.folder !== folder">
              <a :href="hrefOf(g.folder)">{{ g.folder }}</a> <span class="gb-hint">{{ totalOf(g.all) }}</span>
            </h3>
            <ul class="home-rows">
              <li v-for="r in g.shown" :key="r.path" :class="{ 'home-has-act': canGet(r) }">
                <component :is="opens(r) ? 'button' : 'div'" class="home-repo" v-bind="opens(r) ? { type: 'button', 'aria-describedby': 'home-opening', 'aria-busy': opening === r.path } : {}" @click="opens(r) && open(r.path)">
                  <span class="home-name-of" :class="{ 'is-waiting': r.yours }">{{ nameOf(r.path) }}</span>
                  <span class="home-counts"><GbIcon v-if="r.state === 'broken'" name="warn" small />{{ opening === r.path ? 'Opening…' : saidOf(r) }}</span>
                </component>
                <button v-if="canGet(r)" type="button" class="gb-linkbtn home-get" :aria-label="`Get the code of ${r.address}`" :disabled="data.job?.running" @click="code(r)">Get the code</button>
              </li>
            </ul>
            <button v-if="g.folded.length" type="button" class="gb-linkbtn home-fold" @click="showAll(`in ${g.folder}`, $event)">{{ foldOf(g.folded, g.shown.length > 0) }}</button>
          </div>
          <p v-if="data.cut" class="gb-hint">Not every repository is here: {{ data.cut }}.</p>
        </section>
      </template>

      <div v-else class="home-empty">
        <template v-if="folder">
          <p>There is no repository in {{ folder }}.</p>
          <p><a href="#/">See all repositories</a></p>
        </template>
        <template v-else>
          <p>There is no git repository in <span class="home-mono">{{ data.folder }}</span>.</p>
          <p class="gb-hint">Start home in the folder that holds yours: <span class="home-mono">git board home &lt;folder&gt;</span></p>
          <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="asked" @click="again">Look again</button>
          <HomeOrganizations :rows="organizations" :alone="data.alone" :job="data.job" @changed="load(true)" @failed="lost" />
        </template>
      </div>
    </template>
  </main>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import '@/theme'; // keeps <html data-theme> in step with the computer's
import GbIcon from '@/components/GbIcon.vue';
import HomeForgeNews from '@/components/HomeForgeNews.vue';
import HomeIssue from '@/components/HomeIssue.vue';
import HomeOrganizations from '@/components/HomeOrganizations.vue';
import HomeSearch from '@/components/HomeSearch.vue';
import { enter, getCode, getHome, markRead, nameInHome, openBoard, type HomeIssue as Shown, type HomeNews, type HomeRepository, type HomeRows, type HomeStep } from '@/api/home';
import { ApiError } from '@/api/http';
import { ago } from '@/work';

const data = ref<HomeRows | null>(null);
const error = ref('');
const out = ref(false); // home does not answer this browser: only its own words help
const asked = ref(false); // Read again, until it is done
const opening = ref(''); // the row clicked, until its board is there
const all = ref<string[]>([]); // the lists shown whole
const head = ref<HTMLElement | null>(null);

// what the page shows, from its address: a folder, #/github.com/lab-a, a
// search, #/search/<filter>, or an issue, #/issue/<name>. A folder with one of
// those names is #/./search
interface View { kind: 'folder' | 'search' | 'issue'; name: string }
const viewOf = (): View => {
  if (location.hash.startsWith('#/code=')) return { kind: 'folder', name: '' }; // start() takes it
  const text = location.hash.replace(/^#\/?/, '');
  const [, kind, rest] = /^(search|issue)(?:\/(.*))?$/.exec(text) ?? [];
  try {
    if (kind) return { kind: kind as View['kind'], name: decodeURIComponent(rest ?? '') };
    return { kind: 'folder', name: decodeURIComponent(text).replace(/^\.\//, '').replace(/\/+$/, '') };
  } catch {
    return { kind: 'folder', name: '' }; // an address that is none
  }
};
const view = ref(viewOf());
const issue = ref<Shown | null>(null); // the one shown
const missed = ref(false); // the issue asked for is not here
const folder = computed(() => (view.value.kind === 'folder' ? view.value.name : ''));
const hrefOf = (path: string) => '#/' + (/^(search|issue)(\/|$)/.test(path) ? './' : '') + path.split('/').map(encodeURIComponent).join('/');
// the folders above what is shown: an issue's are its repository's
const at = computed(() => (view.value.kind === 'issue' ? (issue.value?.repository.split('/').slice(0, -1).join('/') ?? '') : folder.value));
const crumbs = computed(() => (at.value ? at.value.split('/').map((name, i, parts) => ({ name, path: parts.slice(0, i + 1).join('/') })) : []));
const here = (path: string) => !folder.value || path === folder.value || path.startsWith(folder.value + '/');

const repos = computed(() => (data.value?.repositories ?? []).filter((r) => here(r.path)));
const waits = computed(() => (data.value?.waits ?? []).filter((r) => here(r.repository)));
const news = computed(() => (data.value?.news ?? []).filter((n) => !n.waits && here(n.repository))); // the others are in the rows of what waits
const onForges = computed(() => (data.value?.on_forges ?? []).filter((n) => !n.waits && here(n.repository)));
const lists = computed(() => (folder.value ? [] : (data.value?.forge_lists ?? []).filter((l) => l.problem || l.others || l.cut)));
const work = computed(() => (data.value?.work ?? []).filter((r) => here(r.repository)));
const organizations = computed(() => (data.value?.organizations ?? []).filter((o) => here(o.place) || folder.value.startsWith(`${o.place}/`)));
const left = computed(() => repos.value.filter((r) => r.state === 'reading').length);
const yours = computed(() => waits.value.filter((r) => r.yours));
const fresh = computed(() => yours.value.flatMap((r) => r.new ?? []));
const waiting = computed(() => [
  { key: 'yours', title: 'Waits for you', rows: yours.value, none: 'Nothing waits for you.' },
  { key: 'news', title: '', rows: [], none: '' }, // its place, between the two: its rows are others
  { key: 'anyone', title: 'Waits for anyone', rows: waits.value.filter((r) => !r.yours), none: 'Nothing waits for anyone.' },
]);
const shown = <T,>(key: string, rows: T[]) => (all.value.includes(key) ? rows : rows.slice(0, 10));

const parent = (path: string) => path.split('/').slice(0, -1).join('/');
const nameOf = (path: string) => (path === '.' ? (data.value?.folder.split('/').at(-1) ?? path) : path.split('/').at(-1));
// nothing to do there: folded, as a folder can hold hundreds
const quiet = (r: HomeRepository) => ((r.state === 'no-board' || r.state === 'listed') && !(r.issues && r.open)) || (r.state === 'read' && !r.open && !r.reason);
const groups = computed(() => {
  const by = new Map<string, HomeRepository[]>();
  for (const r of repos.value) by.set(parent(r.path), [...(by.get(parent(r.path)) ?? []), r]);
  return [...by].sort(([a], [b]) => a.localeCompare(b)).map(([name, list]) => {
    // where something waits comes first
    const rows = [...list].sort((a, b) => b.yours - a.yours || b.anyone - a.anyone || b.open - a.open || a.path.localeCompare(b.path));
    const whole = all.value.includes(`in ${name}`);
    return { folder: name, all: list, shown: whole ? rows : rows.filter((r) => !quiet(r)), folded: whole ? [] : rows.filter(quiet) };
  });
});
const foldOf = (rows: HomeRepository[], others: boolean) => {
  const more = others ? ' more' : '';
  const none = rows.filter((r) => r.state === 'no-board').length;
  const archived = rows.filter((r) => r.state === 'listed' && r.archived).length;
  const listed = rows.filter((r) => r.state === 'listed').length - archived;
  const closed = rows.length - none - archived - listed;
  return [closed && `${closed}${more} with nothing open`, none && `${none}${more} without a board`, archived && `${archived}${more} archived`, listed && `${listed}${more} without a folder`].filter(Boolean).join(', ');
};

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
const sentence = (s: string) => (s.charAt(0).toUpperCase() + s.slice(1)).replace(/^Sign off qa$/, 'Sign off QA');
const saysOf = (n: HomeNews) => sentence(n.what) + (n.who.length ? `, by ${n.who.join(', ')}` : '');
const stepOf = (s: HomeStep) => `${s.number}/${s.of} ${s.name}`;
const counts = (rows: HomeRepository[]) => {
  const sum = (of: 'yours' | 'anyone' | 'open') => rows.reduce((n, r) => n + r[of], 0);
  return [sum('yours') && `${sum('yours')} for you`, sum('anyone') && `${sum('anyone')} for anyone`, `${sum('open')} open`].filter(Boolean).join(' · ');
};
// a folder's total is not one until all of it is read
const totalOf = (rows: HomeRepository[]) => {
  const reading = rows.filter((r) => r.state === 'reading').length;
  if (reading === rows.length) return 'Reading…';
  return counts(rows) + (reading ? ' so far' : '');
};
const saidOf = (r: HomeRepository) => {
  if (r.state === 'broken') return `Can’t be read: ${r.reason}`;
  if (r.state === 'reading') return 'Reading…';
  return [(r.state === 'read' || r.issues) && counts([r]), r.archived && 'Archived', r.fork && 'Fork', r.reason && sentence(r.reason), r.later && sentence(r.later)].filter(Boolean).join(' · ');
};

const opens = (r: HomeRepository) => !['broken', 'reading', 'listed'].includes(r.state);
// home made its folder, or none: an archived one gets it with the code
const canGet = (r: HomeRepository) => !!r.address && (!!r.made || (r.state === 'listed' && !!r.archived && !r.reason));
async function code(r: HomeRepository) {
  try {
    await getCode(r.address!);
  } catch (e) {
    failed(e);
  }
  await load(true);
}

const headline = computed(() => {
  if (out.value) return 'Home is not open here';
  if (view.value.kind === 'search') return 'Search';
  if (view.value.kind === 'issue') return issue.value?.shown_title ?? (missed.value ? 'No such issue here' : 'Reading the issue…');
  if (!data.value) return error.value ? 'Home can’t be read' : 'Looking for repositories…';
  if (!repos.value.length) return 'No repository found';
  const n = yours.value.length;
  if (n) return `${plural(n, 'issue waits', 'issues wait')} for you`;
  return left.value ? 'Reading your repositories…' : 'Nothing waits for you';
});
const status = computed(() => {
  if (left.value) return `Still reading: ${plural(left.value, 'repository', 'repositories')} left.`;
  if (asked.value) return 'Reading again…';
  return 'All repositories are read.';
});
watch([headline, folder], () => (document.title = `${folder.value || view.value.kind !== 'folder' ? '' : yours.value.length ? `(${yours.value.length}) ` : ''}${view.value.kind === 'folder' ? folder.value || 'Home' : headline.value}`), { immediate: true });

function loaded(i: Shown | null) {
  issue.value = i;
  missed.value = !i;
  if (i) void read([{ repository: i.repository, id: i.id, events: (i.events ?? []).map((e) => e.id) }]);
}
const issueHref = (n: { repository: string; id: string }) => `#/issue/${encodeURIComponent(nameInHome(n))}`;
// marks what this page showed: what came since stays new
async function read(rows: Pick<HomeNews, 'repository' | 'id' | 'events'>[]) {
  try {
    await markRead(rows.map((n) => ({ repository: n.repository, id: n.id, events: n.events })));
    const gone = (n?: HomeNews) => rows.some((x) => x.id === n?.id);
    if (data.value) data.value = { ...data.value, news: data.value.news.filter((n) => !gone(n)), on_forges: (data.value.on_forges ?? []).filter((n) => !gone(n)), waits: data.value.waits.map((w) => (gone(w.new) ? { ...w, new: undefined } : w)) };
    await load(true);
  } catch (e) {
    failed(e);
  }
}
// the search box: in a folder, of that folder
const typed = ref(view.value.kind === 'search' ? view.value.name : '');
function search() {
  const text = typed.value.trim();
  const within = folder.value && !/(^|\s)-?repo:/.test(text) ? `repo:${/\s/.test(folder.value) ? `"${folder.value}"` : folder.value} ` : '';
  location.hash = '#/search/' + encodeURIComponent(within + text);
}

let timer = 0;
async function load(again = false) {
  clearTimeout(timer);
  try {
    data.value = await getHome(again);
    error.value = '';
    out.value = false;
    if (!data.value.reading) asked.value = false;
  } catch (e) {
    failed(e);
    asked.value = false;
  }
  clearTimeout(timer);
  // a page nobody sees reads nothing, nor one that gets no answer
  if (!document.hidden && !out.value) timer = window.setTimeout(() => void load(), data.value?.reading || data.value?.job?.running ? 400 : 10_000);
}
// showAll shows a list whole. The button goes: the first row it held back
// has the focus after it.
async function showAll(key: string, e: MouseEvent) {
  const list = (e.currentTarget as HTMLElement).parentElement!.querySelector('ul')!;
  const had = new Set(list.children);
  all.value.push(key);
  await nextTick();
  [...list.children].find((li) => !had.has(li))?.querySelector<HTMLElement>('a, button')?.focus();
}
function failed(e: unknown) {
  error.value = e instanceof Error ? e.message : String(e);
  if (e instanceof ApiError && e.code === 'not-connected') {
    out.value = true;
    data.value = null;
  }
}
// lost is for what a part of the page can't say itself
function lost(e: unknown) {
  if (e instanceof ApiError && e.code === 'not-connected') failed(e);
}
// start gives back the code of the address, if it has one, then reads
async function start() {
  let refused: unknown;
  await enter().catch((e: unknown) => (refused = e));
  await load();
  if (refused && out.value) failed(refused); // says more than the reading does
}
function again() {
  asked.value = true;
  void load(true);
}

async function open(repository: string, issue = '', key = repository + issue) {
  if (opening.value) return;
  // without a board, home itself shows the issue
  if (issue && data.value?.repositories.some((r) => r.path === repository && r.issues)) return void (location.hash = issueHref({ repository, id: issue }));
  opening.value = key;
  try {
    location.assign((await openBoard(repository, issue)).url);
  } catch (e) {
    opening.value = '';
    if (e instanceof ApiError && e.code === 'not-connected') return failed(e);
    clearTimeout(timer); // the reason stays until the next look
    timer = window.setTimeout(() => void load(), 10_000);
    error.value = `${repository}: ${e instanceof Error ? e.message : String(e)}`;
    await nextTick();
    window.scrollTo({ top: 0 });
  }
}

const onHash = () => {
  view.value = viewOf();
  if (location.hash.startsWith('#/code=')) return void start(); // pasted over this page's address
  issue.value = null;
  missed.value = false;
  if (!out.value) error.value = ''; // it says how to open home
  typed.value = view.value.kind === 'search' ? view.value.name : '';
  all.value = [];
  window.scrollTo({ top: 0 });
  void nextTick(() => head.value?.focus({ preventScroll: true }));
};
const onSeen = () => !document.hidden && void load();
const onShow = () => (opening.value = ''); // back from a board
onMounted(() => {
  window.addEventListener('hashchange', onHash);
  window.addEventListener('pageshow', onShow);
  document.addEventListener('visibilitychange', onSeen);
  void start();
});
onBeforeUnmount(() => {
  clearTimeout(timer);
  window.removeEventListener('hashchange', onHash);
  window.removeEventListener('pageshow', onShow);
  document.removeEventListener('visibilitychange', onSeen);
});
</script>

<style>
/* not scoped: HomeSearch and HomeIssue have the same rows; no board loads it */
.home-header { position: sticky; top: 0; z-index: 30; }
.home-header .logo-mark { display: block; height: 2rem; aspect-ratio: 1; background: var(--primary); mask: url('/git-board.svg') center / contain no-repeat; }
.home-name { margin-left: var(--space-3); padding-left: var(--space-3); border-left: var(--border-w) solid var(--border); font-weight: var(--w-bold); font-size: var(--fs-h5); line-height: var(--lh-tight); }
.home-library { margin-left: var(--space-4); }
.home-search { display: flex; flex: 1; justify-content: flex-end; gap: var(--space-2); min-width: 0; margin-left: var(--space-4); }
.home-search .epfl-input { flex: 0 1 24rem; min-width: 0; }
.home { max-width: 60rem; }
.home h1:focus, .home h2:focus { outline: none; } /* told to a screen reader, no control */
.home-crumbs { display: flex; flex-wrap: wrap; gap: var(--space-1) var(--space-2); font-size: .875rem; color: var(--fg-muted); overflow-wrap: anywhere; }
.home .gb-lead { margin-bottom: 0; }
.home-note { margin-bottom: var(--space-4); }
.home-bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-2) var(--space-3); padding: var(--space-2) 0; border-top: var(--border-w) solid var(--border); border-bottom: var(--border-w) solid var(--border); font-size: .875rem; color: var(--fg-muted); }
.home section { margin-top: var(--space-5); }
.home h2 { display: flex; align-items: baseline; gap: .5rem; margin-bottom: var(--space-2); }
.home h3 { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 0 var(--space-3); margin: var(--space-4) 0 0; padding: var(--space-1) var(--space-2) var(--space-1) 0; border-bottom: var(--border-w) solid var(--border); font-size: .875rem; font-weight: normal; overflow-wrap: anywhere; }
.home-n { font-size: 1rem; font-weight: normal; color: var(--fg-muted); }
.home-rows { list-style: none; margin: 0; padding: 0; }
.home-rows li { border-bottom: var(--border-w) solid var(--border-subtle); }
.home-row { display: flex; align-items: flex-start; gap: var(--space-3); box-sizing: border-box; width: 100%; padding: var(--space-3) var(--space-2); border: 0; background: transparent; color: var(--fg); font: inherit; text-align: left; }
button.home-row { cursor: pointer; }
a.home-row { text-decoration: none; }
button.home-row:hover, a.home-row:hover { background: var(--bg-subtle); }
button.home-row:focus-visible, a.home-row:focus-visible { outline: var(--focus-w) solid var(--primary-hover); outline-offset: -.125rem; }
.home-row .gb-icon { flex: none; width: 1rem; margin-top: .2rem; color: var(--fg-muted); }
.home-dot { flex: none; width: .5rem; height: .5rem; margin: .45rem .25rem 0; border: var(--border-w) solid var(--fg-muted); border-radius: 50%; }
.home-dot.is-yours { border-color: var(--primary); background: var(--primary); }
.home-main { display: flex; flex-direction: column; gap: var(--space-1); flex: 1; min-width: 0; overflow-wrap: anywhere; }
.home-title { font-weight: var(--w-bold); }
.home-asked { font-size: .875rem; }
.home-meta { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-3); font-size: .8125rem; color: var(--fg-muted); }
.home-crumbs a, .home h3 a { display: inline-block; min-height: 1.5rem; line-height: 1.5rem; }
.home-mono { font-family: var(--font-mono); }
.home-chip { padding: 0 .375rem; border: var(--border-w) solid var(--border); border-radius: var(--radius); font-size: .75rem; }
.home-when { flex: none; margin-top: .125rem; text-align: right; }
/* a repository is a line: there can be hundreds */
.home-repo { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0 var(--space-3); box-sizing: border-box; width: 100%; min-height: 2.25rem; padding: var(--space-1) var(--space-2); border: 0; background: transparent; color: var(--fg); font: inherit; font-size: .9375rem; text-align: left; }
button.home-repo { cursor: pointer; }
button.home-repo:hover { background: var(--bg-subtle); }
button.home-repo:focus-visible { outline: var(--focus-w) solid var(--primary-hover); outline-offset: -.125rem; }
.home-name-of { min-width: 0; overflow-wrap: anywhere; }
.home-name-of.is-waiting { font-weight: var(--w-bold); }
.home-counts { display: flex; align-items: center; gap: var(--space-2); font-size: .8125rem; color: var(--fg-muted); }
.home-fold { text-align: left; font-weight: normal; min-height: 2.25rem; padding: var(--space-1) var(--space-2); font-size: .8125rem; }
.home-all { margin-left: auto; font-size: .875rem; font-weight: normal; }
.home-new { display: flex; align-items: flex-start; }
.home-new .home-row { flex: 1; min-width: 0; }
.home-new .gb-icon-btn { flex: none; margin-top: var(--space-1); color: var(--fg-muted); }
.home-more { min-height: 1.5rem; margin-top: var(--space-3); }
.home-has-act { display: flex; align-items: center; gap: var(--space-2); }
.home-has-act .home-repo { flex: 1; min-width: 0; }
.home-get { flex: none; min-height: 2.25rem; padding: 0 var(--space-2); font-size: .8125rem; font-weight: normal; }
.home-org { display: flex; flex-wrap: wrap; align-items: flex-start; justify-content: space-between; gap: var(--space-2) var(--space-4); padding: var(--space-3) var(--space-2); }
.home-org .home-main { flex: 1 1 18rem; }
.home-org .gb-icon { width: 1rem; color: var(--fg-muted); }
.home-acts { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-4); }
.home-org .gb-linkbtn { min-height: 1.5rem; font-size: .875rem; font-weight: normal; }
.home-add, .home-ask { display: flex; flex-direction: column; gap: var(--space-2); max-width: 36rem; margin: var(--space-3) 0 var(--space-4); padding: var(--space-4); border: var(--border-w) solid var(--border); border-radius: var(--radius); overflow-wrap: anywhere; }
.home-add p, .home-ask p { margin: 0; }
.home-ask:focus { outline: none; } /* its buttons have the focus next */
.home-ask ul { max-height: 16rem; overflow: auto; margin: var(--space-2) 0 0; padding-left: 1.25rem; font-size: .875rem; }
.home-ask summary { cursor: pointer; font-size: .875rem; }
.home-auto { display: flex; align-items: center; gap: var(--space-2); margin-top: var(--space-3); font-size: .875rem; }
.home-list { margin: var(--space-2) 0 0; overflow-wrap: anywhere; }
.home-empty { padding: var(--space-4) 0; overflow-wrap: anywhere; }
@media (max-width: 47.99rem) {
  .home-header { flex-wrap: wrap; height: auto; padding: var(--space-3) 1rem; row-gap: var(--space-3); }
  .home-search { flex-basis: 100%; margin-left: 0; }
  .home-search .epfl-input { flex: 1; }
  .home { padding: 1.5rem 1rem 2rem; }
  .home-row, .home-repo, .home-fold, .home-org, .home-get { padding-inline: 0; }
  .home-repo, .home-fold { min-height: 2.75rem; }
  .home h3 { padding-right: 0; }
}
</style>
