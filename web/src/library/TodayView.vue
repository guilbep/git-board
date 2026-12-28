<!-- What waits for a person, what is new for them, and who is at work. -->
<template>
  <div class="lib-list">
    <article v-for="w in yours.slice(0, moreYours)" :key="w.repository + w.id" class="gb-row" data-needs>
      <RepoTile v-if="at.get(w.repository)" :repo="at.get(w.repository)!" />
      <div>
        <a class="gb-name" :href="issueHref(w)">{{ w.title }}</a>
        <span class="lib-block">{{ sentence(w.what) }}<template v-if="w.new">. New: {{ newsOf(w.new) }}</template></span>
        <span class="gb-mono lib-block">{{ w.address }}</span>
      </div>
      <button type="button" class="gb-btn" data-tone="needs" :aria-label="`Open ${w.title}`" :aria-busy="opening === w.repository + w.id" @click="$emit('issue', w.repository, w.id)">{{ opening === w.repository + w.id ? 'Opening' : 'Open' }}</button>
    </article>
  </div>
  <button v-if="yours.length > moreYours" type="button" class="gb-btn lib-more" @click="moreYours += most">Show {{ Math.min(most, yours.length - moreYours) }} more</button>
  <p v-else-if="data.yours > yours.length" class="gb-dim">And {{ data.yours - yours.length }} more, after these.</p>
  <section v-if="fresh.length" class="lib-part">
    <header><h2 class="gb-h2">New for you</h2><button type="button" class="gb-btn" @click="$emit('read', fresh)">Mark all as read</button></header>
    <div v-for="n in fresh.slice(0, most)" :key="n.repository + n.id" class="gb-line">
      <div><a :href="n.url ?? issueHref(n)" :target="n.url && '_blank'" :rel="n.url && 'noopener noreferrer'"><strong>{{ n.title }}</strong></a><span class="gb-dim">{{ newsOf(n) }}, {{ ago(n.at) }}</span><span class="gb-mono gb-dim">{{ n.address }}</span></div>
      <button type="button" class="gb-btn" :aria-label="`Mark as read: ${n.title}`" @click="$emit('read', [n])"><LineIcon name="check" /></button>
    </div>
    <p v-if="fresh.length > most" class="gb-dim">And {{ fresh.length - most }} more: read these first.</p>
  </section>
  <section v-if="lists.length" class="lib-part gb-dim">
    <template v-for="l in lists" :key="l.host">
      <p v-if="l.problem">The list of {{ l.host }} did not come: {{ l.problem }}.</p>
      <p v-if="l.others || l.cut"><a :href="safeHref(l.url)" target="_blank" rel="noopener noreferrer">{{ l.cut ? 'More' : `${l.others} more` }} on {{ l.host }}</a>{{ l.cut ? ' than is read here' : ', in repositories of no organization here' }}</p>
    </template>
  </section>
  <section v-if="agents.length" class="lib-part">
    <h2 class="gb-h2">At work</h2>
    <TreeLine v-for="t in agents" :key="t.dir" :tree="t" :repo="t.repository" :opening="opening === t.dir" :programs="programs" @open="$emit('tree', t, $event)" />
  </section>
  <section v-if="anyone.length" class="lib-part">
    <h2 class="gb-h2">Waits for anyone</h2>
    <div v-for="w in anyone.slice(0, more)" :key="w.repository + w.id" class="gb-line">
      <div><a :href="issueHref(w)"><strong>{{ w.title }}</strong></a><span class="gb-dim">{{ sentence(w.what) }}, since {{ ago(w.since) }}</span><span class="gb-mono gb-dim">{{ w.address }}</span></div>
      <button type="button" class="gb-btn" :aria-label="`Open ${w.title}`" :aria-busy="opening === w.repository + w.id" @click="$emit('issue', w.repository, w.id)">Open</button>
    </div>
    <button v-if="anyone.length > more" type="button" class="gb-btn lib-more" @click="more += most">Show {{ Math.min(most, anyone.length - more) }} more</button>
    <p v-else-if="data.anyone > anyone.length" class="gb-dim">And {{ data.anyone - anyone.length }} more, after these. Each repository’s own board has all of them.</p>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import type { HomeCheckout, HomeNews, HomePrograms, HomeRepository, HomeRows } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import { safeHref } from '@/links';
import { ago } from '@/work';
import RepoTile from './RepoTile.vue';
import TreeLine from './TreeLine.vue';
import { issueHref } from './links';
import type { Way } from './opening';
import { newsOf, sentence } from './words';

const props = defineProps<{ data: HomeRows; at: Map<string, HomeRepository>; opening: string; programs: HomePrograms | null }>();
defineEmits<{ issue: [repository: string, id: string]; tree: [tree: HomeCheckout, way: Way]; read: [rows: HomeNews[]] }>();
const most = 20;
const moreYours = ref(most);
const more = ref(most); // of what waits for anyone
const yours = computed(() => props.data.waits.filter((w) => w.yours));
const anyone = computed(() => props.data.waits.filter((w) => !w.yours));
const fresh = computed(() => [...props.data.news, ...(props.data.on_forges ?? [])].filter((n) => !n.waits));
const lists = computed(() => (props.data.forge_lists ?? []).filter((l) => l.problem || l.others || l.cut));
const agents = computed(() => props.data.work.filter((t) => t.agent || t.terminal));
</script>
