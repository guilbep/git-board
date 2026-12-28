<!-- The boards of a server that a person may see, what waits for them there,
     and a search in all of them. -->
<template>
  <main v-if="closed" class="gb hosted-door">
    <h1 class="gb-h1">{{ closed.code === 'login' ? 'Log in to see your boards' : 'This page is closed for now' }}</h1>
    <p role="status">{{ sentence(closed.message) }}.</p>
    <a v-if="closed.code === 'login'" class="gb-btn" data-tone="main" href="/login?to=%2F">Log in</a>
    <button v-else type="button" class="gb-btn" data-tone="main" @click="again">Try again</button>
  </main>
  <div v-else class="gb lib">
    <nav class="gb-rail lib-rail" aria-label="Main">
      <div class="gb-mark"><span class="lib-mark" aria-hidden="true" />git-board</div>
      <a href="/" aria-current="page"><LineIcon name="library" /><span>Boards</span>{{ data?.projects.length }}</a>
      <div class="lib-foot">
        <LooksPicker />
        <p v-if="data" class="hosted-me">{{ data.me.name }}<br /><span class="gb-mono">{{ data.me.login }} at {{ data.host }}</span></p>
        <button type="button" class="lib-auto" @click="logout">Log out</button>
      </div>
    </nav>
    <main class="lib-main">
      <p v-if="error" class="gb-note" data-needs role="alert"><strong>Something did not work</strong>{{ sentence(error) }}</p>
      <p v-if="data?.problem" class="gb-note" role="status">{{ data.problem }}.</p>
      <header class="lib-top"><h1 class="gb-h1">{{ headline }}</h1></header>

      <label class="gb-search"><LineIcon name="search" /><span class="lib-hidden">Search the issues of all boards</span><input v-model="asked" type="search" placeholder="Search the issues of all boards" /></label>

      <section v-if="asked.trim()" class="lib-part" aria-label="Found">
        <p class="gb-dim" role="status">{{ foundSaid }}</p>
        <div v-for="h in found?.hits" :key="h.project + h.id" class="gb-line">
          <div><a :href="issueAt(h)"><strong>{{ h.title }}</strong></a><span class="gb-dim">{{ h.status === 'closed' ? 'Closed, changed' : 'Changed' }} {{ ago(h.at) }}</span><span class="gb-mono gb-dim">{{ nameOf(h) }}</span></div>
        </div>
      </section>

      <template v-else-if="data">
        <section v-if="data.waits.length" class="lib-part">
          <h2 class="gb-h2">Waits for you</h2>
          <div class="lib-list">
            <article v-for="w in data.waits.slice(0, waiting)" :key="w.project + w.id" class="gb-row" data-needs>
              <div><strong class="gb-name">{{ w.title }}</strong><span class="lib-block">{{ sentence(w.what ?? '') }}, since {{ ago(w.at) }}</span><span class="gb-mono lib-block">{{ nameOf(w) }}</span></div>
              <a class="gb-btn" data-tone="needs" :href="issueAt(w)" :aria-label="`Open ${w.title}`">Open</a>
            </article>
          </div>
          <button v-if="data.waits.length > waiting" type="button" class="gb-btn lib-more" @click="waiting += most">Show {{ Math.min(most, data.waits.length - waiting) }} more</button>
        </section>
        <section v-if="data.news.length" class="lib-part">
          <h2 class="gb-h2">New for you</h2>
          <div v-for="n in data.news.slice(0, most)" :key="n.project + n.id" class="gb-line">
            <div><a :href="issueAt(n)"><strong>{{ n.title }}</strong></a><span class="gb-dim">{{ sentence(n.what ?? '') }}, {{ ago(n.at) }}</span><span class="gb-mono gb-dim">{{ nameOf(n) }}</span></div>
          </div>
          <p v-if="data.news.length > most" class="gb-dim">And {{ data.news.length - most }} more: read these first.</p>
        </section>
        <section class="lib-part">
          <header class="hosted-head"><h2 class="gb-h2">Boards</h2><button type="button" class="gb-btn" :disabled="data.looking" @click="look">{{ data.looking ? 'Looking' : 'Look for new projects' }}</button></header>
          <div v-if="data.projects.length" class="lib-list">
            <article v-for="p in data.projects" :key="p.path" class="gb-row">
              <span class="gb-tile" data-kind="none"><LineIcon name="board" /></span>
              <div>
                <a class="gb-name" :href="boardAt(p.path)">{{ p.path }}</a>
                <span v-if="p.about" class="gb-dim gb-sub">{{ p.about }}</span>
                <span v-if="p.late" class="lib-wrong"><LineIcon name="warn" />{{ p.late }}.</span>
                <span v-else-if="p.broken" class="lib-wrong"><LineIcon name="warn" />This board does not read. The server's log says why.</span>
              </div>
              <span class="gb-dim hosted-count">{{ p.open }} open<template v-if="p.changed"><br />{{ ago(p.changed) }}</template></span>
            </article>
          </div>
          <div v-else class="gb-empty">
            <strong>{{ data.reading ? 'Reading the projects' : 'No board for you here' }}</strong>
            <p>{{ data.reading ? `The server asks ${data.host} which there are. This takes a minute or two the first time.` : `This page has the projects that have a board and that ${data.host} shows you.` }}</p>
          </div>
        </section>
        <section class="lib-part">
          <h2 class="gb-h2">Projects without a board</h2>
          <button v-if="!bare" type="button" class="gb-btn" :disabled="busy !== ''" @click="showBare">{{ busy === 'bare' ? 'Asking' : 'Show them' }}</button>
          <div v-else-if="bare.length" class="lib-list">
            <article v-for="p in bare" :key="p.path" class="gb-row">
              <span class="gb-tile" data-kind="none"><LineIcon name="branch" /></span>
              <div><span class="gb-name">{{ p.path }}</span><span v-if="p.about" class="gb-dim gb-sub">{{ p.about }}</span></div>
              <button v-if="p.start" type="button" class="gb-btn" :aria-label="`Start a board for ${p.path}`" :disabled="busy !== ''" @click="start(p.path)">{{ busy === p.path ? 'Starting' : 'Start a board' }}</button>
              <span v-else class="gb-dim">Who pushes there can start one</span>
            </article>
          </div>
          <p v-else class="gb-dim">None: each project that you see has one.</p>
        </section>
      </template>
      <p v-else-if="!error" class="gb-dim" role="status">Reading</p>
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { closed, message } from '@/api/http';
import { getBare, getLibrary, lookForProjects, searchLibrary, startBoard, type BareProject, type Library, type LibraryHits, type LibraryIssue } from '@/api/library';
import { logout } from '@/api/people';
import LineIcon from '@/design/LineIcon.vue';
import LooksPicker from '@/library/LooksPicker.vue';
import { plural, sentence } from '@/library/words';
import { ago } from '@/work';

const most = 20;
const waiting = ref(most);
const data = ref<Library | null>(null);
const error = ref('');
const asked = ref('');
const found = ref<LibraryHits | null>(null);

const boardAt = (path: string) => `/r/${path.split('/').map(encodeURIComponent).join('/')}/`;
const issueAt = (i: LibraryIssue) => `${boardAt(i.project)}#/issues/${encodeURIComponent(i.id)}`;
const nameOf = (i: LibraryIssue) => (i.number ? `${i.project} ${i.number}` : `${i.project} ${i.id.slice(0, 7)}`);
const headline = computed(() => (!data.value ? 'Your boards' : data.value.waits.length ? `${plural(data.value.waits.length, 'issue waits', 'issues wait')} for you` : 'Nothing waits for you'));
const foundSaid = computed(() => {
  if (!found.value) return 'Searching';
  const { hits, total, missing } = found.value;
  const n = total > hits.length ? `${total} issues, the last ${hits.length} that changed` : plural(total, 'issue', 'issues');
  return missing.length ? `${n}. ${plural(missing.length, 'board does', 'boards do')} not read this filter: ${missing.join(', ')}` : n;
});
const again = () => location.reload();
const bare = ref<BareProject[] | null>(null);
const busy = ref(''); // 'bare', or the project whose board is started
async function doing(what: string, f: () => Promise<unknown>) {
  busy.value = what;
  try {
    await f();
    error.value = '';
  } catch (e) {
    error.value = message(e);
  }
  busy.value = '';
}
async function look() {
  await doing('look', lookForProjects);
  bare.value = null;
  await read();
}
const showBare = () => doing('bare', async () => (bare.value = (await getBare()).projects));
const start = (project: string) =>
  doing(project, async () => {
    await startBoard(project);
    location.assign(boardAt(project));
  });

async function read() {
  if (document.hidden || closed.value) return;
  try {
    data.value = await getLibrary();
    error.value = '';
  } catch (e) {
    error.value = message(e);
  }
}

let timer: ReturnType<typeof setInterval> | undefined;
let wait: ReturnType<typeof setTimeout> | undefined;
let asking: AbortController | undefined;
onMounted(() => {
  void read();
  timer = setInterval(() => void read(), 60_000);
  document.addEventListener('visibilitychange', read);
});
onBeforeUnmount(() => {
  clearInterval(timer);
  clearTimeout(wait);
  asking?.abort();
  document.removeEventListener('visibilitychange', read);
});
// the first time, the boards come one after the other
watch(data, (d) => (d?.reading || d?.looking) && setTimeout(() => void read(), 3000));
watch(asked, (q) => {
  clearTimeout(wait);
  asking?.abort();
  found.value = null;
  if (!q.trim()) return;
  wait = setTimeout(async () => {
    const mine = (asking = new AbortController());
    try {
      const f = await searchLibrary(q.trim(), mine.signal);
      if (!mine.signal.aborted) [found.value, error.value] = [f, ''];
    } catch (e) {
      if (!mine.signal.aborted) error.value = message(e);
    }
  }, 250);
});
</script>

<style scoped>
.hosted-door { box-sizing: border-box; display: flex; flex-direction: column; align-items: flex-start; gap: 16px; min-height: 100vh; padding: 20vh max(20px, calc(50vw - 240px)); }
.hosted-head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 8px 16px; }
.hosted-me { padding: 8px; overflow-wrap: anywhere; }
.hosted-count { text-align: end; white-space: nowrap; font-size: 14px; }
</style>
