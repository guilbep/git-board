<!-- The issues of every repository that is read, by one filter: the last
     changed first, 50 at a time. Boards not read yet answer as they come. -->
<template>
  <form role="search" @submit.prevent="$emit('search', typed.trim())">
    <label class="gb-search"><LineIcon name="search" :size="20" /><input v-model="typed" type="search" aria-label="Search the issues of all repositories" placeholder="Words, or is:open assignee:@me" enterkeyhint="search" autocomplete="off" spellcheck="false" /></label>
  </form>
  <div class="lib-chips" role="group" aria-label="Filters">
    <button v-for="q in quick" :key="q.words" type="button" class="gb-chip" :aria-pressed="has(q.words)" @click="toggle(q.words)">{{ q.name }}</button>
  </div>
  <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
  <p v-if="filter" class="gb-dim lib-said" role="status">{{ said }}</p>
  <div v-if="hits.length">
    <div v-for="x in hits" :key="x.repository + x.id" class="gb-line lib-hit">
      <RepoTile v-if="at.get(x.repository)" :repo="at.get(x.repository)!" />
      <div>
        <a :href="issueHref(x)"><strong>{{ x.title }}</strong></a>
        <span class="gb-dim">{{ x.status === 'open' ? 'Open' : 'Closed' }}, {{ ago(x.updated) }}</span>
        <span class="gb-mono gb-dim">{{ x.address }}</span>
      </div>
    </div>
  </div>
  <button v-if="data && hits.length < data.total" type="button" class="gb-btn lib-more" :disabled="busy" @click="load(true)">Show {{ Math.min(50, data.total - hits.length) }} more</button>
  <section v-if="data?.missing.length" class="lib-part">
    <h2 class="gb-h2">Not searched</h2>
    <div v-for="m in data.missing.slice(0, 10)" :key="m.path" class="gb-line"><div><span class="gb-mono">{{ m.path }}</span><span class="gb-dim">{{ sentence(m.reason ?? '') }}</span></div></div>
    <p v-if="data.missing.length > 10" class="gb-dim">And {{ data.missing.length - 10 }} more.</p>
  </section>
  <p v-if="data?.comments" class="gb-dim">The comments of {{ plural(data.comments, 'issue', 'issues') }} are not read yet.</p>
  <details class="lib-words" :open="!filter">
    <summary>What you can write</summary>
    <dl>
      <template v-for="w in [REPO, ...GRAMMAR]" :key="w.term"><dt class="gb-mono">{{ w.term }}</dt><dd>{{ w.means }}</dd></template>
    </dl>
    <p class="gb-dim">Each repository reads the fields that it has: one without the field finds nothing for it.</p>
  </details>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { searchHome, type HomeHit, type HomeRepository, type HomeResults } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import { GRAMMAR, REPO } from '@/filterhelp';
import { ago } from '@/work';
import RepoTile from './RepoTile.vue';
import { issueHref } from './links';
import { plural, sentence } from './words';

const props = defineProps<{ filter: string; at: Map<string, HomeRepository> }>();
const emit = defineEmits<{ search: [filter: string] }>();
const typed = ref(props.filter);
const data = ref<HomeResults | null>(null);
const hits = ref<HomeHit[]>([]);
const error = ref('');
const busy = ref(false);

const quick = [{ name: 'Open', words: 'is:open' }, { name: 'Yours', words: 'assignee:@me' }, { name: 'Nobody’s', words: 'no:assignee' }];
const words = computed(() => typed.value.split(/\s+/).filter(Boolean)); // a word not searched yet counts too
const has = (w: string) => words.value.includes(w);
function toggle(w: string) {
  typed.value = (has(w) ? words.value.filter((x) => x !== w) : [w, ...words.value]).join(' ');
  emit('search', typed.value);
}

const said = computed(() => {
  const d = data.value;
  if (!d) return error.value ? '' : 'Searching.';
  const left = d.left ? ` Still reading ${plural(d.left, 'repository', 'repositories')}.` : '';
  if (!d.total) return left ? `Nothing so far.${left}` : 'No issue has all of that.';
  return `${plural(d.total, 'issue', 'issues')}, the last changed first.${left}`;
});

let timer = 0;
let asked: AbortController | null = null;
async function load(more = false) {
  clearTimeout(timer);
  asked?.abort();
  const mine = (asked = new AbortController());
  busy.value = true;
  try {
    const d = await searchHome(props.filter, more ? hits.value.length : 0, mine.signal);
    if (mine !== asked) return;
    const known = new Set(hits.value.map((x) => x.repository + x.id));
    hits.value = more ? [...hits.value, ...d.issues.filter((x) => !known.has(x.repository + x.id))] : d.issues;
    data.value = d;
    error.value = '';
    if (d.left && !more) timer = window.setTimeout(() => void load(), 400);
  } catch (e) {
    if (mine !== asked) return;
    error.value = e instanceof Error ? e.message : String(e);
    data.value = null;
    hits.value = [];
  } finally {
    if (mine === asked) busy.value = false;
  }
}
function end() {
  clearTimeout(timer);
  asked?.abort();
  asked = null;
}
watch(() => props.filter, (f) => {
  end();
  typed.value = f;
  [data.value, hits.value, error.value] = [null, [], ''];
  if (f) void load();
}, { immediate: true });
onBeforeUnmount(end);
</script>
