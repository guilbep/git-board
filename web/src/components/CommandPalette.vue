<!-- ⌘K: what's typed is the board's filter (one syntax, the server's), on
     every issue, open first; its first row puts it into the board's Filter
     box. An issue at once by its #number, id or full address, and the commands (a view,
     New issue, Insights, Settings, Sync, the filters, shortcuts). Nothing
     typed: the issues opened lately, then the commands. -->
<template>
  <GbDialog v-model="paletteOpen" position="top" warm @show="onShow" @hide="onHide">
    <div class="cp" role="dialog" aria-label="Filter the issues, jump to one, or run a command" @keydown="onKey">
      <div class="cp-search">
        <GbIcon name="search" small />
        <input
          ref="input"
          v-model="query"
          class="cp-input"
          type="text"
          role="combobox"
          aria-expanded="true"
          aria-controls="cp-list"
          :aria-activedescendant="results[active] ? `cp-${results[active]!.key}` : undefined"
          :placeholder="`Filter the issues, ${example(latest(all).map((i) => ({ project: i.number, numbers: forgeNumbers(i) })))}, or a command`"
          autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other"
          @keydown.down.prevent="move(1)"
          @keydown.up.prevent="move(-1)"
          @keydown.enter.prevent="run(results[active])"
          @keydown.tab="complete"
        />
        <kbd class="cp-esc">Esc</kbd>
      </div>
      <ul id="cp-list" class="cp-list" role="listbox">
        <template v-for="(item, i) in results" :key="item.key">
          <li v-if="i === 0 || results[i - 1]!.group !== item.group" class="cp-group" role="presentation">{{ item.group }}</li>
          <!-- picked by moving the mouse onto it, not by rows sliding under a
               still pointer (a move without movement): Enter would open
               that issue instead of the first row -->
          <li
            :id="`cp-${item.key}`"
            class="cp-item"
            :class="{ 'is-active': i === active }"
            role="option"
            :aria-selected="i === active"
            @mousemove="(e: MouseEvent) => (e.movementX || e.movementY) && (active = i)"
            @click="run(item)"
          >
            <GbIcon :name="item.icon" small />
            <span class="cp-label">{{ item.label }}</span>
            <span v-if="item.keys" class="cp-keys"><kbd v-for="k in item.keys" :key="k">{{ keyLabel(k) }}</kbd></span>
            <span v-else-if="item.hint" class="cp-hint">{{ item.hint }}</span>
          </li>
        </template>
        <li v-if="error" class="cp-empty" role="status">{{ error }}</li>
      </ul>
      <!-- the palette's own keys, and the way to every other one -->
      <p class="cp-foot">
        <span><kbd>↑</kbd><kbd>↓</kbd> move</span>
        <span><kbd>↵</kbd> open</span>
        <span v-if="suggestions.length"><kbd>Tab</kbd> complete</span>
        <button type="button" class="cp-foot-help" @click="showShortcuts"><kbd v-if="!query">?</kbd> every shortcut</button>
      </p>
    </div>
  </GbDialog>
</template>

<script setup lang="ts">
import GbDialog from '@/components/GbDialog.vue';
import { computed, nextTick, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { findIssue, listIssues, type Found, type Issue } from '@/api';
import { values } from '@/colors';
import { filtersHidden, helpAfterPalette, newIssueRequested, openShortcuts, paletteOpen, recentIssues, recordRecent, typedAhead } from '@/commands';
import { message } from '@/issue';
import { isName, showIssue } from '@/openissue';
import { cycleOn, me, sees, when } from '@/me';
import { forgeNumbers } from '@/idlabel';
import { example, jumps, latest, numberName, rank, recentName } from '@/palette';
import { suggest } from '@/viewfilter';
import { helpOpen } from '@/shortcuts';
import { byId, keyContext, keyLabel, noteUse } from '@/keys';
import GbIcon, { type IconName } from '@/components/GbIcon.vue';

const props = defineProps<{ views: string[] }>();
const route = useRoute();
const router = useRouter();

// keys: the entry's shortcut, drawn as keys (keys.ts's spelling: Mod, Alt)
type Entry = { key: string; label: string; group: string; icon: IconName; hint?: string | undefined; keys?: string[] | undefined; keep?: boolean; act: () => void };

const query = ref('');
const active = ref(0);
const input = ref<HTMLInputElement | null>(null);
const found = ref<Issue[] | null>(null); // the filter's answer; null: not yet
const named = ref<Found | null>(null); // the issue of an address typed or pasted
const searching = ref(false);
const error = ref('');

// status: → status:ready, …: Tab takes the first, as the board's box offers them
const suggestions = computed(() => suggest(query.value, values.value).slice(0, 4));
function complete(e: KeyboardEvent) {
  const s = suggestions.value[0];
  if (!s) return;
  noteUse('complete');
  e.preventDefault();
  query.value = s;
}

// the shortcut list, once the palette has closed (commands.ts)
const showShortcuts = openShortcuts;
function onHide() {
  if (!helpAfterPalette.value) return;
  helpAfterPalette.value = false;
  helpOpen.value = true;
}
// the palette is a modal with one box: Tab completes, or stays (it would
// leave for the browser's address bar); ? in an empty box is the shortcut
// list, as everywhere else, and after something it is part of the search
function onKey(e: KeyboardEvent) {
  if (e.key === 'Tab') {
    e.preventDefault();
    return;
  }
  if (e.key !== '?' || query.value || e.ctrlKey || e.metaKey || e.altKey) return;
  e.preventDefault();
  noteUse('help');
  showShortcuts();
}

async function onShow() {
  query.value = typedAhead.value;
  typedAhead.value = '';
  active.value = 0;
  await nextTick();
  input.value?.focus();
}

// the jumps by number or id are among what the filter finds: the server's
// words find a number (2528), #2528 and an id's first 7 characters, so the
// page never asks for every issue
const all = computed<Issue[]>(() => found.value ?? []);

// The filter runs on the server once typing pauses, on every issue (no
// is:open added: the board shows the same issues for it); only the latest
// answer counts.
let timer: ReturnType<typeof setTimeout> | undefined;
let asked = 0;
watch(query, (typed) => {
  active.value = 0;
  clearTimeout(timer);
  const f = typed.trim();
  error.value = '';
  named.value = null;
  searching.value = !!f;
  if (!f) {
    found.value = null;
    return;
  }
  const mine = ++asked;
  timer = setTimeout(async () => {
    try {
      if (isName(f)) {
        const res = await findIssue(f);
        if (mine !== asked) return;
        found.value = [];
        if (res.id) named.value = res;
        else error.value = res.note ?? '';
        return;
      }
      const res = (await listIssues({ filter: f, limit: 50 })).items;
      if (mine === asked) found.value = res;
    } catch (e) {
      if (mine === asked) {
        found.value = [];
        error.value = message(e);
      }
    } finally {
      if (mine === asked) searching.value = false;
    }
  }, 150);
});
watch(paletteOpen, (open) => {
  if (!open) {
    clearTimeout(timer);
    asked++;
  }
});

// number: as a card names it, GB-30 or #36
function openIssue(id: string, title: string, number?: string) {
  recordRecent({ id, title, number });
  showIssue(router, id);
}
const go = (path: string) => () => void router.push(path);

// Into the board's Filter box: on the board, the same view; elsewhere, the
// board's first one.
function filterBoard(f: string) {
  void router.push({ path: '/', query: route.path === '/' ? { ...route.query, issue: undefined, filter: f } : { filter: f } });
}

const commands = computed<Entry[]>(() => [
  // with an issue open: its panel's keys, as commands
  ...(keyContext.value.includes('panel')
    ? (['next', 'prev', 'wide'] as const).map((id): Entry => {
        const s = byId(id)!;
        return { key: id, label: s.what, group: 'Commands', icon: id === 'wide' ? 'expand' : id === 'next' ? 'down' : 'up', keys: s.keys, act: () => press(s.keys[0]!) };
      })
    : []),
  { key: 'new', label: 'New issue', group: 'Commands', icon: 'plus', keys: ['c'], act: () => { newIssueRequested.value = true; if (route.path !== '/') void router.push('/'); } },
  ...props.views.map((v): Entry => ({ key: `view-${v}`, label: `View: ${v}`, group: 'Commands', icon: 'tag', act: () => void router.push({ path: '/', query: { view: v } }) })),
  { key: 'inbox', label: 'Inbox', group: 'Commands', icon: 'inbox', act: go('/inbox') },
  ...(cycleOn.value ? [{ key: 'work', label: 'Work', group: 'Commands', icon: 'user', act: go('/work') } satisfies Entry] : []),
  { key: 'insights', label: 'Insights', group: 'Commands', icon: 'chart', act: go('/insights') },
  ...(sees.value ? [{ key: 'releases', label: 'Releases', group: 'Commands', icon: 'tag', act: go('/releases') } satisfies Entry] : []),
  { key: 'settings', label: 'Settings', group: 'Commands', icon: 'settings', act: go('/settings') },
  { key: 'sync', label: 'Sync: where your issues go', group: 'Commands', icon: 'sync', act: go('/settings/sync') },
  { key: 'add-forge', label: 'Add a forge', group: 'Commands', icon: 'plus', act: go('/settings/sync?add=1') },
  // its chip in the header goes with the last step
  ...(me.value?.login ? [] : [{ key: 'start', label: 'Set up this board', group: 'Commands', icon: 'check', act: go('/start') } satisfies Entry]),
  { key: 'filters', label: filtersHidden.value ? 'Show the filters' : 'Hide the filters', group: 'Commands', icon: 'filter', act: () => { filtersHidden.value = !filtersHidden.value; if (route.path !== '/') void router.push('/'); } },
  { key: 'keys', label: 'Keyboard shortcuts', group: 'Commands', icon: 'title', keys: ['?'], act: () => (helpOpen.value = true) },
]);

// a panel key, pressed once the palette has closed: the panel's own
// handler acts, as for the key itself
function press(key: string) {
  setTimeout(() => window.dispatchEvent(new KeyboardEvent('keydown', { key })), 0);
}

// "GB-30 · 2 Oct": its number, else its id, and its last change
function hint(i: Issue, number: string | undefined): string {
  const name = i.number ?? (number ? `#${number}` : i.id.slice(0, 7));
  return i.updated_at ? `${name} · ${when(i.updated_at)}` : name;
}

function issueEntry(i: Issue, group: string): Entry {
  const number = forgeNumbers(i)[0];
  return { key: `${group}-${i.id}`, label: i.shown_title, group, icon: i.status === 'closed' ? 'closed' : 'open', hint: hint(i, number), act: () => openIssue(i.id, i.shown_title, numberName(i)) };
}

// An exact #number or id first, at once (Enter opens it); else the filter
// for the board; then the commands, and the issues the filter finds.
const results = computed<Entry[]>(() => {
  const f = query.value.trim();
  if (!f) {
    const recent = recentIssues().map((r): Entry => ({ key: `r-${r.id}`, label: r.title, group: 'Opened lately', icon: 'clock', hint: recentName(r) ?? r.id.slice(0, 7), act: () => openIssue(r.id, r.title, recentName(r)) }));
    return [...recent, ...commands.value];
  }
  if (isName(f)) { // an address is no filter: the issue it names, or why there is none
    const n = named.value;
    return n?.id ? [{ key: `n-${n.id}`, label: n.title ?? '', group: 'Jump to', icon: 'open', hint: n.id.slice(0, 7), act: () => { recordRecent({ id: n.id!, title: n.title ?? '' }); showIssue(router, n.id!, n.note); } }] : [];
  }
  const items = all.value.map((i) => ({ key: i.id, label: i.shown_title, id: i.id, numbers: forgeNumbers(i), project: i.number, counted: i.counted, issue: i }));
  const jumped = jumps(f, items).map((j) => j.issue);
  const n = found.value?.length ?? 0;
  const filterRow: Entry = { key: 'filter', label: `Filter the board by «${f}»`, group: 'Filter', icon: 'filter', hint: searching.value || !found.value ? '…' : `${n} ${n === 1 ? 'issue' : 'issues'}`, act: () => filterBoard(f) };
  const issues = latest(found.value ?? []).filter((i) => !jumped.some((j) => j.id === i.id)).slice(0, 10);
  const completions = suggestions.value.map((s, i): Entry => ({ key: `s-${s}`, label: s, group: 'Complete', icon: 'filter', keys: i ? undefined : ['Tab'], keep: true, act: () => {
    query.value = s;
    input.value?.focus();
  } }));
  return [...jumped.map((i) => issueEntry(i, 'Jump to')), filterRow, ...completions, ...rank(f, commands.value).slice(0, 4), ...issues.map((i) => issueEntry(i, 'Issues'))];
});

function move(d: number) {
  const n = results.value.length;
  if (n) active.value = (active.value + d + n) % n;
  void nextTick(() => document.getElementById(`cp-${results.value[active.value]?.key}`)?.scrollIntoView({ block: 'nearest' }));
}

function run(item: Entry | undefined) {
  if (!item) return;
  if (!item.keep) paletteOpen.value = false;
  item.act();
}
</script>

<style scoped>
.cp { width: min(40rem, calc(100vw - 2rem)); margin-top: 10vh; background: var(--bg); border: var(--border-w) solid var(--edge); box-shadow: var(--shadow-float); border-radius: 12px; }
.cp-search { display: flex; align-items: center; gap: .625rem; padding: .75rem 1rem; border-bottom: var(--border-w) solid var(--line); color: var(--dim); }
.cp-input { flex: 1; min-width: 0; border: 0; outline: none; background: none; color: var(--ink); font: inherit; font-size: 1.0625rem; }
.cp-esc, .cp-hint { font-family: var(--font-mono); font-size: .75rem; color: var(--dim); }
.cp-esc { padding: .05rem .375rem; border: var(--border-w) solid var(--edge); }
.cp-list { max-height: min(26rem, 60vh); margin: 0; padding: .375rem 0; overflow-y: auto; list-style: none; }
.cp-group { padding: .5rem 1rem .25rem; font-size: .75rem; font-weight: var(--w-bold); text-transform: uppercase; letter-spacing: .06em; color: var(--cool); }
.cp-item { display: flex; align-items: center; gap: .625rem; padding: .5rem 1rem; cursor: pointer; color: var(--ink); }
.cp-item.is-active { background: var(--cool-bg); box-shadow: inset 3px 0 0 var(--cool); }
.cp-label { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cp-empty { padding: 1rem; color: var(--dim); }
.cp-keys { display: inline-flex; gap: .1875rem; }
.cp kbd { min-width: .75rem; padding: 0 .3125rem; border: var(--border-w) solid var(--edge); border-bottom-width: .125rem; border-radius: var(--radius); background: var(--bg); color: var(--ink); font-family: var(--font-sans); font-size: .75rem; line-height: 1.35; text-align: center; }
.cp-foot { display: flex; flex-wrap: wrap; align-items: center; gap: .375rem 1rem; margin: 0; padding: .5rem 1rem; border-top: var(--border-w) solid var(--line); color: var(--dim); font-size: .78125rem; }
.cp-foot > span, .cp-foot-help { display: inline-flex; align-items: center; gap: .25rem; }
.cp-foot-help { margin-left: auto; padding: 0; border: 0; background: none; color: inherit; font: inherit; cursor: pointer; }
.cp-foot-help:hover { color: var(--ink); }
.cp-foot-help:focus-visible { outline: var(--focus-w) solid var(--cool); outline-offset: .125rem; }
</style>
