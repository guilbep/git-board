<!-- Home's search (docs/guide/home.md): one filter over every board, the last
     changed first, 50 at a time. Boards that are not read yet answer as they
     come. -->
<template>
  <p v-if="error" class="gb-error" role="alert">{{ error }}</p>
  <p v-if="filter && data" class="home-bar" role="status">{{ said }}</p>
  <ul v-if="hits.length" class="home-rows">
    <li v-for="x in hits" :key="x.repository + x.id">
      <a class="home-row" :href="`#/issue/${encodeURIComponent(nameInHome(x))}`">
        <GbIcon :name="x.status === 'open' ? 'open' : 'closed'" small />
        <span class="home-main">
          <span class="home-title">{{ x.title }}</span>
          <span class="home-meta"><span class="home-mono">{{ x.address }}</span><span>{{ x.status === 'open' ? 'Open' : 'Closed' }}</span></span>
        </span>
        <span class="gb-hint home-when">{{ ago(x.updated) }}</span>
      </a>
    </li>
  </ul>
  <button v-if="data && hits.length < data.total" type="button" class="gb-linkbtn home-more" :disabled="busy" @click="load(true)">Show {{ Math.min(50, data.total - hits.length) }} more</button>

  <section v-if="data?.missing.length" aria-labelledby="home-missing">
    <h2 id="home-missing" class="h5">Not searched <span class="home-n">{{ data.missing.length }}</span></h2>
    <ul class="home-rows">
      <li v-for="m in data.missing.slice(0, 10)" :key="m.path" class="home-repo"><span class="home-mono">{{ m.path }}</span><span class="home-counts">{{ (m.reason ?? '').charAt(0).toUpperCase() + (m.reason ?? '').slice(1) }}</span></li>
    </ul>
    <p v-if="data.missing.length > 10" class="gb-hint">And {{ data.missing.length - 10 }} more.</p>
  </section>

  <p v-if="data?.comments" class="gb-hint">The comments of {{ data.comments }} {{ data.comments === 1 ? 'issue' : 'issues' }} are not read yet.</p>

  <details class="home-words" :open="!filter">
    <summary>What you can write</summary>
    <dl>
      <template v-for="w in [REPO, ...GRAMMAR]" :key="w.term"><dt><code>{{ w.term }}</code></dt><dd>{{ w.means }}</dd></template>
    </dl>
    <p class="gb-hint">Each board reads the fields it has: a repository without the field finds nothing for it.</p>
  </details>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import GbIcon from '@/components/GbIcon.vue';
import { nameInHome, searchHome, type HomeHit, type HomeResults } from '@/api/home';
import { GRAMMAR, REPO } from '@/filterhelp';
import { ago } from '@/work';

const props = defineProps<{ filter: string }>();
const data = ref<HomeResults | null>(null);
const hits = ref<HomeHit[]>([]);
const error = ref('');
const busy = ref(false);

const said = computed(() => {
  const d = data.value;
  if (!d) return '';
  const left = d.left ? ` Still reading: ${d.left} ${d.left === 1 ? 'repository' : 'repositories'} left.` : '';
  if (!d.total) return left ? `Nothing so far.${left}` : 'No issue matches.';
  return `${d.total} ${d.total === 1 ? 'issue' : 'issues'}, the last changed first.${left}`;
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
    hits.value = more ? [...hits.value, ...d.issues.filter((x) => !hits.value.some((y) => y.id === x.id))] : d.issues;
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
watch(() => props.filter, (f) => {
  clearTimeout(timer);
  if (f) void load();
  else [data.value, hits.value, error.value] = [null, [], ''];
}, { immediate: true });
onBeforeUnmount(() => {
  clearTimeout(timer);
  asked?.abort();
});
</script>

<style scoped>
.home-words { margin-top: var(--space-5); font-size: .875rem; }
.home-words summary { cursor: pointer; }
.home-words dl { display: grid; grid-template-columns: max-content 1fr; gap: var(--space-1) var(--space-4); margin: var(--space-3) 0; }
.home-words dt, .home-words dd { margin: 0; overflow-wrap: anywhere; }
@media (max-width: 47.99rem) {
  .home-words dl { grid-template-columns: 1fr; }
  .home-words dd { margin-bottom: var(--space-2); color: var(--fg-muted); }
}
</style>
