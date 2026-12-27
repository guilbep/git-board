<!-- The chosen repository: what it is, how much of it is here, and its worktrees. -->
<template>
  <aside class="lib-side" aria-label="The chosen repository">
    <button type="button" class="gb-btn lib-back" @click="$emit('back')">Back to the list</button>
    <div class="lib-who">
      <RepoTile :repo="repo" large />
      <div>
        <h2 ref="head" class="gb-h2" tabindex="-1">{{ name }}</h2>
        <span class="gb-mono gb-dim">{{ repo.address || repo.path }}</span>
      </div>
    </div>
    <p v-if="repo.about?.text">{{ repo.about.text }}</p>
    <div v-if="tags.length" class="lib-tags">
      <button v-for="t in tags" :key="t" type="button" class="gb-tag" :title="`Show all with ${t}`" @click="$emit('tag', t)">{{ t }}</button>
    </div>
    <p v-if="repo.reason" :class="repo.state === 'broken' ? 'gb-note' : 'gb-dim'" :data-needs="repo.state === 'broken' || undefined">{{ sentence(repo.reason) }}</p>
    <div class="lib-acts">
      <button v-if="opens" type="button" class="gb-btn" data-tone="main" :aria-busy="opening === repo.path" @click="$emit('open')"><LineIcon name="board" />{{ opening === repo.path ? 'Opening' : 'Open the board' }}</button>
      <button v-if="gets" type="button" class="gb-btn" :data-tone="opens ? undefined : 'main'" :disabled="busy" @click="$emit('get')"><LineIcon name="down" />Get code</button>
      <a v-if="repo.address" class="gb-btn" :href="`https://${repo.address}`" target="_blank" rel="noopener noreferrer"><LineIcon name="forge" />On {{ repo.address.split('/')[0] }}</a>
    </div>
    <section>
      <h3>On this computer</h3>
      <LevelBar :level="repo.level" />
      <p v-if="repo.level === 'code'" class="gb-mono gb-dim">{{ place }}</p>
      <p v-else class="gb-dim">{{ repo.level === 'issues' ? 'Its issues, to read offline. Not its code.' : 'Its name alone.' }}</p>
    </section>
    <section>
      <h3>Issues</h3>
      <p>{{ said }}</p>
    </section>
    <section v-if="trees.length">
      <h3>Worktrees</h3>
      <TreeLine v-for="t in trees" :key="t.dir" :tree="t" :opening="opening === t.dir" @open="$emit('tree', t)" />
    </section>
  </aside>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import type { HomeCheckout, HomeRepository } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import LevelBar from './LevelBar.vue';
import RepoTile from './RepoTile.vue';
import TreeLine from './TreeLine.vue';
import { tagsOf } from './find';
import { sentence } from './words';

const props = defineProps<{ repo: HomeRepository; name: string; place: string; trees: HomeCheckout[]; opens: boolean; gets: boolean; busy: boolean; opening: string }>();
defineEmits<{ back: []; open: []; get: []; tag: [tag: string]; tree: [tree: HomeCheckout] }>();
const head = ref<HTMLElement | null>(null);
defineExpose({ focus: () => head.value?.focus() });
const tags = computed(() => tagsOf(props.repo).slice(0, 12));
const said = computed(() => {
  const r = props.repo;
  if (r.state === 'reading') return 'Reading.';
  if (r.state !== 'read' && !r.issues) return 'None read here.';
  return [`${r.open} open`, r.yours && `${r.yours} wait for you`, r.anyone && `${r.anyone} for anyone`].filter(Boolean).join(', ') + '.';
});
</script>
