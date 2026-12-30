<!-- What every page of a board has beside it: the logo and the repository's
     name, the pages, Issues first (the saved views are its tabs, IndexPage),
     then Sync, badged as an issue's forges are, the search field and one menu
     for you. A rail at the left from 48rem, a bar on top below that.
     The logo is a mask, so it takes the rail's colour. -->
<template>
  <header class="app-header" role="banner">
    <router-link class="gb-logo" to="/">
      <span class="logo-mark" role="img" aria-label="git-board" />
    </router-link>
    <span class="app-name">{{ title }}</span>
    <nav class="gb-nav" aria-label="Main">
      <a v-if="ofLibrary" href="/"><LineIcon name="library" /><span class="nav-word">All boards</span></a>
      <a v-else-if="homeLink" :href="homeLink"><LineIcon name="library" /><span class="nav-word">Home</span></a>
      <!-- an issue's page (/issues/:id) is under Issues too -->
      <router-link to="/" :class="{ active: issuesHere }" :aria-current="issuesHere ? 'page' : undefined"><LineIcon name="board" /><span class="nav-word">Issues</span></router-link>
      <router-link to="/inbox" active-class="active"><LineIcon name="inbox" /><span class="nav-word">Inbox</span><span v-if="inboxCount" class="nav-count" :aria-label="`, ${inboxCount} new`">{{ inboxCount }}</span></router-link>
      <!-- the cycle's work units: with the cycle on alone (experimental) -->
      <router-link v-if="cycleOn" to="/work" active-class="active"><LineIcon name="agent" /><span class="nav-word">Work</span></router-link>
      <router-link to="/insights" active-class="active"><LineIcon name="chart" /><span class="nav-word">Insights</span></router-link>
      <!-- a release's page (/releases/:tag) is under Releases too -->
      <router-link v-if="sees" to="/releases" active-class="active" :class="{ active: releasesHere }" :aria-current="releasesHere ? 'page' : undefined"><LineIcon name="release" /><span class="nav-word">Releases</span></router-link>
      <!-- Settings, as a cog: every /settings page is under it -->
      <router-link to="/settings" class="nav-cog" :class="{ active: settingsHere }" :aria-current="settingsHere ? 'page' : undefined" aria-label="Settings" title="Settings"><GbIcon name="settings" /><span class="nav-word nav-cogword" aria-hidden="true">Settings</span></router-link>
    </nav>
    <!-- the tip, when the header has room for it (else the strip below) -->
    <div ref="tipSlot" class="app-tip"><TipLine v-if="tipWhere === 'header'" /></div>
    <div class="app-right">
      <!-- a new board: the steps left (GET /api/state), to the Start page -->
      <router-link v-if="setupLeft && !me?.login && route.path !== '/start'" to="/start" class="app-setup" data-testid="setup-chip" :title="setupTitle" :aria-label="`Set up: ${setupLeft} ${setupLeft === 1 ? 'step' : 'steps'} left`">
        <span class="app-setup-lead">Set up · </span>{{ setupLeft }}<span class="app-setup-more">{{ setupLeft === 1 ? ' step' : ' steps' }} left</span>
      </router-link>
      <!-- Sync, drawn as an issue's forge button (ForgeIcons): a badge
           while a run goes on, a red one when the last one failed, else
           what waits on origin (the fetch on open, GB-42): its counts to
           receive and to send -->
      <router-link v-if="pushes && !ofLibrary" to="/settings/sync" class="gb-iconbtn gb-sync" active-class="active" :aria-label="`Sync: ${syncWords}`" :title="`Sync: ${syncWords}`">
        <GbIcon name="sync" />
        <span v-if="run?.state === 'running'" class="gb-fbadge is-syncing" aria-hidden="true"><GbIcon name="sync" small /></span>
        <span v-else-if="run?.state === 'failed'" class="gb-fbadge is-conflict" aria-hidden="true"><GbIcon name="warn" small /></span>
        <template v-else>
          <span v-if="waits.receive" class="gb-fcount is-in" data-testid="sync-receive" aria-hidden="true"><GbIcon name="arrow-down" small />{{ waits.receive }}</span>
          <span v-if="waits.send" class="gb-fcount" :class="{ 'is-under': waits.receive }" data-testid="sync-send" aria-hidden="true"><GbIcon name="arrow-up" small />{{ waits.send }}</span>
        </template>
      </router-link>
      <!-- a token the server knows bad (7226651): one click logs in again;
           a good or unknown login shows nothing -->
      <LoginFix v-if="badLogin && !me?.login" :login="badLogin" class="app-login" data-testid="login-pill" @done="reloadSync"><span class="app-login-kind">{{ pill.kind }}: </span>{{ pill.rest }}</LoginFix>
      <!-- the palette, as a search field (Zensical's), and the shortcut
           list's key beside ⌘K: two buttons in one field -->
      <div class="gb-search" role="group" aria-label="Search and shortcuts">
        <button type="button" class="gb-search-go" aria-label="Search: filter or jump to" title="Filter the issues, jump to one, or run a command" aria-keyshortcuts="Meta+K Control+K" @click="paletteOpen = true">
          <GbIcon name="search" />
          <span class="gb-search-label">Search</span>
          <kbd class="gb-search-key" aria-hidden="true">{{ mac ? '⌘K' : 'Ctrl K' }}</kbd>
        </button>
        <button type="button" class="gb-search-key gb-search-help" aria-label="Keyboard shortcuts" title="Keyboard shortcuts (?)" aria-keyshortcuts="?" @click="helpOpen = true">?</button>
      </div>
      <!-- you: the account card (A2), Settings being the nav's cog -->
      <details v-if="me?.me" ref="menu" class="gb-menu" @keydown.esc="close(menu)">
        <summary class="gb-iconbtn" :aria-label="`${me.me.name}: your account`" :title="me.me.name">
          <GbAvatar :name="me.me.name" :src="me.me.avatar_url" dark />
        </summary>
        <AccountCard :me="me.me" :login="me.login" class="gb-menu-panel" @close="close(menu)" />
      </details>
      <router-link v-else to="/settings/you" class="gb-iconbtn" aria-label="Choose who you write as" title="Choose who you write as">
        <GbIcon name="user" />
      </router-link>
    </div>
  </header>
  <div v-if="tipWhere === 'strip'" class="app-tipstrip"><TipLine /></div>
  <!-- the server restarted on another build: this tab still runs the old page code -->
  <p v-if="newBuild" class="gb-alert gb-alert-warning app-newbuild" role="status" data-testid="new-build">
    A new version of git-board is installed, and this tab still shows the old one.
    <button type="button" class="gb-btn gb-btn-primary gb-btn-sm" @click="reloadPage">Reload</button>
  </p>
  <!-- a fresh clone's first open: what the server pulled from origin, or why it couldn't -->
  <p v-if="firstPull && !firstPullHidden" class="gb-alert app-firstpull" :class="firstPull.error ? 'gb-alert-warning' : ''" role="status">
    <template v-if="firstPull.refused"><b>This clone has no board yet.</b> {{ forPage(firstPull.error ?? '') }}.</template>
    <template v-else-if="firstPull.error"><b>This clone has no board yet.</b> {{ firstPull.error }}. Pull it from Sync once {{ firstPull.remote }} answers.</template>
    <template v-else><b>This clone had no board:</b> {{ firstPull.issues }} issue{{ firstPull.issues === 1 ? '' : 's' }} pulled from {{ firstPull.remote }}.</template>
    <button type="button" class="gb-linkbtn" @click="firstPullHidden = true">Hide</button>
  </p>
  <component :is="KeyboardHelp" v-if="KeyboardHelp" />
  <KeyLine />
  <component :is="CommandPalette" v-if="CommandPalette" :views="views" />
  <LiveNotice />
</template>

<script setup lang="ts">
import LiveNotice from '@/components/LiveNotice.vue';
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { helpOpen } from '@/shortcuts';
import KeyLine from '@/components/KeyLine.vue';
import TipLine from '@/components/TipLine.vue';
import { noteUse } from '@/keys';
import { late } from '@/late';
import { openShortcuts, paletteOpen, typedAhead } from '@/commands';
import { board, boardState, cycleOn, loadMe, me, pushes, ofLibrary, sees } from '@/me';
import { fetchOnOpen, loadSync, onStep, readByItself, syncStatus, waiting } from '@/sync';
import { runWords, waitTotal, waitWords } from '@/ways';
import { setFavicon } from '@/favicon';
import GbIcon from '@/components/GbIcon.vue';
import LineIcon from '@/design/LineIcon.vue';
import GbAvatar from '@/components/GbAvatar.vue';
import AccountCard from '@/components/AccountCard.vue';
import LoginFix from '@/components/LoginFix.vue';
import { pillWords, shouldRecheck } from '@/logins';
import { recheckLogins } from '@/api/sync';
import { inbox, loadInbox } from '@/inbox';
import { debounced, onLive } from '@/live';
import { newBuild } from '@/newbuild';
import { homeLink } from '@/homelink';
import { clientId, forPage, getState } from '@/api';

// closed, they are nothing to see: they come after the page, or as they are
// asked for. The keys are heard here, and each opens as it comes
const { part: CommandPalette } = late(() => import('@/components/CommandPalette.vue'), () => paletteOpen.value, 'palette');
const { part: KeyboardHelp } = late(() => import('@/components/KeyboardHelp.vue'), () => helpOpen.value, 'keys');
// what is typed between Ctrl K and the palette is the palette's: a c would
// open New issue
function onKeyAhead(e: KeyboardEvent) {
  if (!paletteOpen.value || CommandPalette.value || e.ctrlKey || e.metaKey || e.altKey) return;
  if (e.key === 'Escape') {
    paletteOpen.value = false;
    typedAhead.value = '';
  }
  else if (e.key === 'Backspace') typedAhead.value = typedAhead.value.slice(0, -1);
  else if (e.key.length === 1) typedAhead.value += e.key;
  else return;
  e.preventDefault();
  e.stopImmediatePropagation();
}

// the saved views, for the palette's jumps
defineProps<{ views: string[] }>();
const route = useRoute();
// the issues, or one issue's page
const issuesHere = computed(() => route.path === '/' || route.path.startsWith('/issues/'));
// every Settings page, under the cog
const settingsHere = computed(() => route.path.startsWith('/settings'));
const run = computed(() => syncStatus.value?.run ?? null);
// what waits on origin, every kind summed (GB-42)
const waits = computed(() => waitTotal(waiting.value));
// the tab's dot: red when the last sync failed or yours wait to be sent,
// teal when theirs wait to be received
watch(() => (run.value?.state === 'failed' ? 'send' : waits.value.receive ? 'get' : waits.value.send ? 'send' : null), setFavicon, { immediate: true });
const reloadPage = () => location.reload();
// the first token the server knows bad, as the pill says it
const badLogin = computed(() => syncStatus.value?.logins?.[0] ?? null);
const pill = computed(() => {
  const [kind = '', rest = ''] = pillWords(syncStatus.value?.logins).split(': ');
  return { kind, rest };
});
// the window's focus, a minute or more after the page opened: the server
// looks at the logins again (a login made in a terminal shows)
const openedAt = Date.now();
let recheckedAt = 0;
const onFocus = () => {
  const now = Date.now();
  if (!shouldRecheck(openedAt, recheckedAt, now)) return;
  recheckedAt = now;
  void recheckLogins().catch(() => {});
};
const syncWords = computed(() => [runWords(run.value), waitWords(waiting.value)].filter(Boolean).join(' · '));
const firstPull = computed(() => board.value?.first_pull);
const firstPullHidden = ref(false);
// Releases, or one release's page
const releasesHere = computed(() => route.path === '/releases' || route.path.startsWith('/releases/'));
// the palette's key, as this keyboard writes it
const mac = /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);

const inboxCount = computed(() => (inbox.value ? inbox.value.follows.length + inbox.value.opened.length : 0));
// the repository's folder, else git-board's; the tab says it too, with the
// inbox's count: "(3) co2-calculator"
const title = computed(() => board.value?.dir.split('/').filter(Boolean).at(-1) || 'git-board');
watch([inboxCount, title], ([n, t]) => (document.title = n ? `(${n}) ${t}` : t), { immediate: true });
// ponytail: every issues event reloads the inbox, debounced; the server
// recomputes it each time (inbox.go says when to keep it instead)
const reloadInbox = debounced(() => void loadInbox());
// a run started or ended
let reads = 0;
const onSeen = () => void readByItself();
const reloadSync = debounced(() => void loadSync(), 200);
// another identity (here, or in another tab: LiveNotice reloads me): another inbox
watch(
  () => me.value?.me?.id,
  (id, was) => {
    if (was && id !== was) void loadInbox();
  },
);

// the board's state: while it is new, the chip says how many steps are left
const state = boardState;
const setupLeft = computed(() => (state.value?.phase === 'new' ? state.value.next.length : 0));
const setupTitle = computed(() => state.value?.next.map((a) => a.say).join('\n') ?? '');
const reloadState = debounced(() => void getState().then((s) => (state.value = s)).catch(() => {}), 300);

const menu = ref<HTMLDetailsElement | null>(null);

// where the tip goes (ADR 0023): the header from 80rem
// when its free space takes a tip, a strip under it from 48rem, else none
const tipSlot = ref<HTMLElement | null>(null);
const slotWidth = ref(0);
const viewport = ref(window.innerWidth);
const remPx = () => parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
const tipWhere = computed<'header' | 'strip' | null>(() => {
  const rem = remPx();
  if (viewport.value >= 80 * rem && slotWidth.value >= 24 * rem) return 'header';
  return viewport.value >= 48 * rem ? 'strip' : null;
});
const slotWatch = new ResizeObserver(([e]) => (slotWidth.value = e?.contentRect.width ?? 0));
const onResize = () => (viewport.value = window.innerWidth);

// a menu folds on a click elsewhere, on a choice in it, and on Escape
function close(d: HTMLDetailsElement | null) {
  if (!d?.open) return;
  d.open = false;
  d.querySelector('summary')?.focus();
}
const fold = (e: MouseEvent) => {
  const d = menu.value;
  if (d?.open && !d.contains(e.target as Node)) d.open = false;
};

let stopLive = () => {};

// ⌘K (Ctrl+K) opens the palette, even from a field; ? the shortcuts,
// unless typing
function onKey(e: KeyboardEvent) {
  if (e.key.toLowerCase() === 'k' && (e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey) {
    e.preventDefault();
    if (!paletteOpen.value) noteUse('palette');
    paletteOpen.value = !paletteOpen.value;
    typedAhead.value = '';
    return;
  }
  if (e.key !== '?' || e.ctrlKey || e.metaKey || e.altKey || e.defaultPrevented) return;
  if (e.target instanceof Element && e.target.closest('input, textarea, select, [contenteditable]')) return;
  e.preventDefault();
  noteUse('help');
  openShortcuts();
}
onBeforeUnmount(() => {
  slotWatch.disconnect();
  window.removeEventListener('resize', onResize);
  window.removeEventListener('keydown', onKeyAhead, { capture: true });
  window.removeEventListener('keydown', onKey);
  window.removeEventListener('focus', onFocus);
  document.removeEventListener('visibilitychange', onSeen);
  clearInterval(reads);
  document.removeEventListener('click', fold);
  stopLive();
});

onMounted(() => {
  if (tipSlot.value) slotWatch.observe(tipSlot.value);
  window.addEventListener('resize', onResize);
  window.addEventListener('keydown', onKeyAhead, { capture: true });
  window.addEventListener('keydown', onKey);
  window.addEventListener('focus', onFocus);
  document.addEventListener('click', fold);
  if (!syncStatus.value) void loadSync();
  if (!me.value) void loadMe();
  // the inbox's count after what the page shows first (it reads every
  // issue you follow), unless the page (the inbox, an issue's panel) read
  // it meanwhile
  setTimeout(() => {
    if (!inbox.value) void loadInbox();
    // what waits on origin, after what the page shows first: once a page
    // load, in the background (sync.ts)
    void (async () => {
      if (!syncStatus.value) await loadSync();
      await fetchOnOpen();
      await readByItself();
    })();
  }, 600);
  reads = window.setInterval(() => void readByItself(), 60_000);
  document.addEventListener('visibilitychange', onSeen);
  if (!state.value) reloadState();
  stopLive = onLive((e) => {
    const own = e.by === clientId;
    if (!own && (e.kind === 'issue' || e.kind === 'inbox' || e.kind === 'resync')) reloadInbox();
    if (e.kind === 'sync') reloadSync();
    // a state reads every forge's tokens: after setup, only a file changed
    // can make the board new again
    const setup = !state.value || setupLeft.value > 0;
    if (e.kind === 'config' || (setup && (e.kind === 'me' || e.kind === 'sync' || e.kind === 'resync' || e.kind === 'issue'))) reloadState();
    onStep(e);
  }, { own: true });
});
</script>

<style scoped>
/* the bar on a narrow window; from 48rem it is the rail at the left */
.app-header { display: flex; align-items: center; height: var(--header-h); padding: 0 var(--gutter); }
.app-header .gb-nav { display: flex; margin-left: 3.5rem; }
.app-header .gb-nav > a { position: relative; text-decoration: none; }
.app-header .gb-nav > a:focus-visible { outline: 2px solid var(--rail-ink); outline-offset: .125rem; }
.logo-mark {
  display: block;
  height: 2rem;
  aspect-ratio: 1;
  mask: url('/git-board.svg') center / contain no-repeat;
  background: var(--rail-ink);
}

.app-setup { padding: .25rem .625rem; border: 1px solid var(--cool); color: var(--cool); font-size: .8125rem; font-weight: 700; text-decoration: none; white-space: nowrap; }
.app-setup:hover { background: var(--cool); color: var(--bg); }

/* the header stays on top while the page scrolls */
.app-header { position: sticky; top: 0; z-index: 30; border: 0; background: var(--rail); color: var(--rail-ink); }
.app-unswitched, .app-firstpull { margin: 0; border-radius: 0; }
/* the nav takes what's left, on one line */
.app-header .gb-nav { flex: 0 1 auto; min-width: 0; align-items: center; }
.app-header .gb-nav > a { flex: none; white-space: nowrap; display: flex; align-items: center; gap: .6875rem; min-height: 2.75rem; padding: 0 .75rem; border-radius: var(--radius); color: var(--rail-dim); font-size: .9375rem; font-weight: 600; }

/* the menu's panel, as the column chooser's */
.gb-menu-panel { position: absolute; z-index: 15; width: 18.75rem; background: var(--bg); border: var(--border-w) solid var(--edge); box-shadow: var(--shadow-float); }

.app-right { display: flex; align-items: center; gap: .75rem; }
/* the space between the nav and the right side: the tip's, when it fits */
.app-tip { flex: 1; display: flex; justify-content: flex-end; min-width: 0; padding: 0 1rem; }
.app-newbuild { display: flex; align-items: center; gap: .75rem; margin: 0; padding: .5rem var(--gutter, 1.75rem); }
.app-tipstrip { display: flex; justify-content: flex-end; align-items: center; min-height: 1.875rem; padding: 0 var(--gutter, 1.75rem); border: 0; background: none; }
.gb-iconbtn { font: inherit; background: none; cursor: pointer; display: inline-flex; align-items: center; justify-content: center; width: 2.75rem; height: 2.75rem; padding: 0; border: 1px solid var(--edge); color: var(--ink); }
.gb-iconbtn:hover, .gb-iconbtn.active { border-color: var(--ink); }
.gb-iconbtn:focus-visible { outline: var(--focus-w) solid var(--cool); outline-offset: 0.125rem; }

/* Sync: the issue's forge button, its badges from head.css */
.gb-sync { position: relative; text-decoration: none; }
.gb-sync:hover { color: var(--cool); }
.gb-sync .gb-fcount, .gb-sync .gb-fbadge { top: -0.375rem; right: -0.375rem; }
.gb-sync .gb-fcount.is-under { top: auto; bottom: -0.375rem; }

/* the login pill (7226651), beside Sync: the set-up chip's look, red.
   :deep, as LoginFix has two roots and so takes no scope of this file (ea8f70e) */
.app-header :deep(.app-login) { padding: .25rem .625rem; border: 1px solid var(--warm); background: none; color: var(--warm); font: inherit; font-size: .8125rem; font-weight: 700; white-space: nowrap; cursor: pointer; }
.app-header :deep(.app-login:hover) { background: var(--warm); color: var(--bg); }
.app-header :deep(.app-login:focus-visible) { outline: var(--focus-w) solid var(--cool); outline-offset: 0.125rem; }

/* the palette, drawn as a search field: grey, its keys at the end; the
   ? keycap is a button of its own */
.gb-search { display: inline-flex; align-items: center; width: 15rem; height: 2.75rem; border: var(--border-w) solid transparent; border-radius: var(--radius); background: var(--panel); }
.gb-search:hover { border-color: var(--edge); }
.gb-search-go { flex: 1; display: inline-flex; align-items: center; gap: .5rem; height: 100%; min-width: 0; padding: 0 .375rem 0 .75rem; border: 0; background: none; color: var(--dim); font: inherit; font-size: var(--fs-sm); cursor: pointer; text-align: left; }
.gb-search-go .gb-icon { flex: none; width: 1.125rem; height: 1.125rem; color: var(--ink); }
.gb-search-go:hover { color: var(--ink); }
.gb-search-label { flex: 1; }
.gb-search-key { padding: .0625rem .375rem; border: var(--border-w) solid var(--line); border-bottom-width: .125rem; border-radius: var(--radius); background: var(--bg); color: var(--dim); font-family: var(--font-sans); font-size: .75rem; line-height: 1.3; }
.gb-search-help { margin-right: .5rem; min-width: 1.5rem; cursor: pointer; font-weight: var(--w-bold); }
.gb-search-help:hover { border-color: var(--ink); color: var(--ink); }
.gb-search-go:focus-visible, .gb-search-help:focus-visible { outline: var(--focus-w) solid var(--cool); outline-offset: 0.125rem; }

/* Settings, the nav's last entry: a cog, the red dot under it when there */
.app-header .gb-nav > a.nav-cog { display: inline-flex; align-items: center; }
.nav-cog .gb-icon { width: 1.25rem; height: 1.25rem; }

.gb-menu { position: relative; }
.gb-menu summary { list-style: none; }
.gb-menu summary::-webkit-details-marker { display: none; }
.gb-menu-panel { right: 0; margin-top: .375rem; font-size: var(--fs-sm); }

.nav-count {
  font-size: 0.75rem;
  font-weight: var(--w-bold);
  margin-left: auto;
  padding: 0 .5rem;
  border-radius: 999px;
  background: var(--warm);
  color: var(--on-warm);
}

.app-name {
  margin-left: var(--space-3);
  padding-left: var(--space-3);
  line-height: 1.1;
  white-space: nowrap;
  border: 0;
  color: var(--rail-ink);
  font-size: 1.1875rem;
  font-weight: 800;
}

/* Between a phone and a wide window the row has no room for the search
   field's words (GB-37: the links ran under it from 800 to 1000 px): the
   field folds to its icon and its ? key. */
@media (min-width: 48rem) and (max-width: 79.99rem) {
  .gb-search { width: auto; }
  .gb-search-go { padding: 0 .5rem 0 .75rem; }
  .gb-search-label, .gb-search-go .gb-search-key { display: none; }
}

/* A new board's chip is its count alone (its title says the words): with
   its words it ran over the Settings cog at 1024 px with wider fonts. */
@media (max-width: 71.99rem) {
  .app-setup-more, .app-setup-lead, .app-login-kind { display: none; }
}

/* Narrower still, down to where the nav takes its own row. */
@media (max-width: 63.99rem) {
  /* a new board's chip ran under the Settings cog with wider fonts
     (Linux, 780 to 960 px): the empty tip slot gives its padding back */
  .app-tip:empty { padding: 0; }
}

/* Under 960 px the repository's name leaves the row: the browser's tab
   says it. */
@media (max-width: 59.99rem) {
  .app-name { display: none; }
}

/* The last 96 px before the nav's own row: the right side tightens,
   and the ? key goes, as on a phone (the ? key of the keyboard still works). */
@media (max-width: 53.99rem) {
  .gb-search-help { display: none; }
  .app-right { gap: .375rem; }
  .app-header .gb-nav { margin-left: 1.5rem; }
}

@media (max-width: 47.99rem) {
  /* The nav moves to its own row, scrolling sideways if it must. */
  .app-header {
    flex-wrap: wrap;
    height: auto;
    padding: var(--space-3) var(--space-3) 0;
    position: static;
    padding-bottom: .5rem;
  }
  .app-header .gb-nav {
    flex-basis: 100%;
    margin-left: calc(-1 * var(--space-3));
    margin-right: calc(-1 * var(--space-3));
    overflow-x: auto;
    order: 3;
    margin-top: .5rem;
    gap: 0;
    padding: 0;
  }
  .app-right { order: 2; }
  .app-tip { display: none; }
  .gb-search { width: 2.75rem; }
  .gb-search-go { justify-content: center; padding: 0; }
  .gb-search-label, .gb-search-key { display: none; }
}

.app-header .gb-nav > a:is(:hover, .active) { background: var(--rail-on); color: var(--rail-ink); }

.app-header .gb-iconbtn { border-color: transparent; border-radius: var(--radius); background: var(--rail-on); color: var(--rail-ink); }

.app-header .gb-search { border-color: transparent; border-radius: var(--radius); background: var(--rail-on); color: var(--rail-ink); }

.app-header .app-setup { border-color: transparent; border-radius: var(--radius); background: var(--rail-on); color: var(--rail-ink); }

.app-header .app-login { border-color: transparent; border-radius: var(--radius); background: var(--warm); color: var(--on-warm); }

.app-header .gb-iconbtn:hover { border-color: var(--rail-dim); }

.app-header .gb-search:hover { border-color: var(--rail-dim); }

.app-header .app-setup:hover { border-color: var(--rail-dim); }

.app-header .gb-search :is(.gb-search-go, .gb-search-key, .gb-icon) { color: var(--rail-ink); }

.app-header .gb-search-key { border-color: var(--rail-dim); background: none; }

.app-header .gb-menu-panel { border-color: var(--line); border-radius: 12px; color: var(--ink); }

@media (min-width: 48rem) {
  :global(body:has(.app-header)) { padding-left: var(--rail-w); }
  .app-header { position: fixed; inset: 0 auto 0 0; display: flex; flex-flow: row wrap; align-content: flex-start; gap: .25rem; box-sizing: border-box; width: var(--rail-w); height: 100dvh; padding: 1.125rem .75rem; overflow-y: auto; scrollbar-width: none; }

  .app-header .app-name { display: block; flex: 1; min-width: 0; margin: 0; padding: 0 0 0 .25rem; overflow: hidden; text-overflow: ellipsis; align-self: center; }
  .app-header .gb-nav { flex: 1 0 100%; flex-direction: column; align-items: stretch; gap: .25rem; margin: 1rem 0 0; }

  .app-header .app-tip { display: none; }
  .app-header .app-right { position: sticky; top: 100%; flex: 1 0 100%; flex-wrap: wrap; gap: .5rem; padding: 0 .25rem; }

  .app-header .gb-search { order: -1; flex: 1 0 100%; width: auto; }
  .app-header .gb-menu-panel { position: fixed; right: auto; bottom: 1rem; left: calc(var(--rail-w) + .5rem); width: 21rem; }
}

@media (min-width: 48rem) and (max-width: 74.99rem) {
  .app-header .app-name { display: none; }
  .app-header .gb-search-label { display: none; }

  .app-header .gb-search-go .gb-search-key { display: none; }
  .app-header .app-right { min-width: 0; justify-content: center; padding: 0; }

  .app-header .app-setup-lead { display: none; }
  .app-header .app-setup-more { display: none; }

  .app-header .app-login-kind { display: none; }
  .app-header .nav-count { position: absolute; top: 0; right: 0; margin: 0; padding: 0 .3125rem; }

  .app-header .gb-search { flex: none; flex-direction: column; width: 2.75rem; height: auto; padding-bottom: .375rem; }
  .app-header .gb-search-go { flex: none; justify-content: center; width: 100%; height: 2.75rem; padding: 0; }

  .app-header .gb-search-help { display: inline-block; margin: 0; }
}

@media (max-width: 47.99rem) {
  .app-header .app-name { display: block; margin-left: .25rem; overflow: hidden; text-overflow: ellipsis; }
  .app-header .app-right { margin-left: auto; }
}

.gb-fcount:not(.is-in) { background: var(--warm); color: var(--on-warm); }
.app-header :focus-visible { outline-color: var(--rail-ink); }
.app-header .gb-nav > a::after { content: none; }
@media (min-width: 48rem) {
  .app-header .gb-logo { padding-left: .5rem; }
}
@media (min-width: 48rem) and (max-width: 74.99rem) {
  .app-header .nav-word { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .app-header .gb-logo { padding: 0 0 0 .375rem; }
  .app-header .gb-nav > a { position: relative; justify-content: center; padding: 0; }
}
@media (max-width: 47.99rem) {
  .app-header .gb-nav > a { min-height: 2.5rem; padding: 0 .625rem; }
  .app-header .gb-nav > a > .gb-i { display: none; }
}
.app-header > * { box-sizing: border-box; }
@media (max-width: 47.99rem) {
  .app-header .gb-nav > a { padding: 0 .5rem; font-size: .875rem; }
}
</style>
