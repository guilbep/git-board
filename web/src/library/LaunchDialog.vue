<!-- Ctrl K: one box that opens anything here. The arrows choose, Enter opens. -->
<template>
  <dialog ref="box" class="gb lib-launch" aria-label="Open anything" @close="$emit('close')" @click.self="box?.close()">
    <label class="gb-search"><LineIcon name="search" :size="20" /><input v-model="typed" role="combobox" aria-expanded="true" aria-controls="lib-found" :aria-activedescendant="rows[at] ? `lib-f${at}` : undefined" aria-label="Open anything" placeholder="A repository, a worktree, an issue, or what to do" autocomplete="off" spellcheck="false" autofocus @keydown="onKey" /></label>
    <ul id="lib-found" ref="list" role="listbox" aria-label="Found">
      <li v-for="(t, i) in rows" :id="`lib-f${i}`" :key="t.id" role="option" :aria-selected="i === at" @pointermove="at = i" @click="run(t, $event.shiftKey)">
        <RepoTile v-if="t.repo" :repo="t.repo" /><span v-else class="gb-tile" data-kind="none"><LineIcon :name="t.icon" :size="20" /></span>
        <span class="lib-what"><strong>{{ t.name }}</strong><span class="gb-dim gb-sub">{{ t.also }}</span></span>
        <span class="lib-says gb-dim">{{ t.says }}</span>
      </li>
    </ul>
    <p class="lib-hidden" role="status">{{ rows.length ? `${rows.length} found` : 'Nothing found' }}</p>
    <p v-if="!rows.length" class="gb-dim lib-none">Nothing here has that name.</p>
    <p class="gb-dim lib-keys"><span><kbd>Enter</kbd> opens it</span><span v-if="rows[at]?.show"><kbd>Shift</kbd> <kbd>Enter</kbd> shows it here</span></p>
  </dialog>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { searchHome, type HomeHit, type HomeRepository } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import RepoTile from './RepoTile.vue';
import { searchHref } from './address';
import { fits, type Thing } from './launch';
import { issueHref } from './links';

const props = defineProps<{ things: Thing[]; at: Map<string, HomeRepository> }>();
const emit = defineEmits<{ close: [] }>();
const box = ref<HTMLDialogElement | null>(null);
const list = ref<HTMLElement | null>(null);
const typed = ref('');
const at = ref(0);
const hits = ref<HomeHit[]>([]);

const to = (href: string) => () => void (location.hash = href);
const rows = computed<Thing[]>(() => {
  const words = typed.value.trim();
  const here = fits(props.things, words, words ? 7 : 9);
  if (!words) return here;
  return [
    ...here,
    ...hits.value.map((x): Thing => ({ id: `i:${x.repository}#${x.id}`, name: x.title, also: x.address, says: x.status === 'open' ? 'Issue' : 'Closed issue', icon: 'check', repo: props.at.get(x.repository), go: to(issueHref(x)) })),
    { id: 'search', name: `Search the issues for “${words}”`, also: 'In all repositories', says: '', icon: 'search', go: to(searchHref(words)) },
  ];
});

let timer = 0;
let asked: AbortController | null = null;
function end() {
  clearTimeout(timer);
  asked?.abort();
}
watch(typed, (t) => {
  end();
  at.value = 0;
  hits.value = [];
  const words = t.trim();
  if (words.length < 2) return;
  timer = window.setTimeout(async () => {
    const mine = (asked = new AbortController());
    // half a filter is no fault of the person's: the rest is still there
    const got = await searchHome(words, 0, mine.signal).catch(() => null);
    if (mine === asked && !mine.signal.aborted) hits.value = got?.issues.slice(0, 5) ?? [];
  }, 180);
});

function run(t: Thing | undefined, show: boolean) {
  if (!t) return;
  box.value?.close();
  emit('close'); // now: the browser's own event comes later, and a Ctrl K before it was lost
  if (show && t.show) t.show();
  else t.go();
}
function onKey(e: KeyboardEvent) {
  if (e.isComposing) return;
  const n = rows.value.length;
  if (e.key === 'Enter') run(rows.value[at.value], e.shiftKey);
  else if (e.key === 'ArrowDown' && n) at.value = (at.value + 1) % n;
  else if (e.key === 'ArrowUp' && n) at.value = (at.value + n - 1) % n;
  else return;
  e.preventDefault();
  void nextTick(() => list.value?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' }));
}
onMounted(() => box.value?.showModal());
onBeforeUnmount(end);
</script>
