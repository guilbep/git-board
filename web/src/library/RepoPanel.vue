<!-- The chosen repository: what it is, how much of it is here, and its worktrees. -->
<template>
  <aside class="lib-side" aria-label="The chosen repository">
    <button type="button" class="gb-btn lib-back" @click="$emit('back')">Back to the list</button>
    <div class="lib-who">
      <RepoTile :repo="repo" large />
      <div>
        <h2 ref="head" class="gb-h2" tabindex="-1">{{ name }}</h2>
        <span class="gb-mono gb-dim">{{ repo.address || repo.origin || repo.path }}</span>
      </div>
    </div>
    <p v-if="repo.about?.text">{{ repo.about.text }}</p>
    <label class="lib-kind">Kind
      <select :value="repo.about?.yours ? repo.about.kind : ''" @change="$emit('kind', ($event.target as HTMLSelectElement).value)">
        <option value="">{{ guess }}</option>
        <option v-for="(label, k) in kinds" :key="k" :value="k">{{ label }}</option>
      </select>
    </label>
    <div v-if="tags.length" class="lib-tags">
      <button v-for="t in tags" :key="t" type="button" class="gb-tag" :title="`Show all with ${t}`" @click="$emit('tag', t)">{{ t }}</button>
    </div>
    <p v-if="repo.reason" :class="repo.state === 'broken' ? 'gb-note' : 'gb-dim'" :data-needs="repo.state === 'broken' || undefined">{{ sentence(repo.reason) }}</p>
    <div class="lib-acts">
      <OpenButton v-if="ways.length" :ways="ways" :label="last ? `Open ${last.branch || last.dir} of ${name}` : `Open ${name}`" main settings :busy="opening === repo.path" @open="$emit('open', $event)" @settings="$emit('settings')" />
      <p v-if="last && ways[0]?.way === 'editor'" class="gb-dim">Opens <span class="gb-mono">{{ last.branch || last.dir }}</span>, the worktree you used last. </p>
      <button v-if="last" type="button" class="gb-btn" data-size="small" @click="$emit('own')">Use the main worktree</button>
      <button v-if="here" type="button" class="gb-btn" @click="$emit('branch')"><LineIcon name="branch" />New worktree</button>
      <button v-if="here" type="button" class="gb-btn" @click="$emit('run')"><LineIcon name="play" />Run</button>
      <button v-if="repo.address || repo.origin" type="button" class="gb-btn" @click="$emit('fork')"><LineIcon name="fork" />Fork to your account</button>
      <button v-if="gets" type="button" class="gb-btn" :data-tone="ways.some((w) => w.way !== 'forge') ? undefined : 'main'" :disabled="busy" @click="$emit('get')"><LineIcon name="down" />Get code</button>
    </div>
    <section>
      <h3>On this computer</h3>
      <LevelBar :level="repo.level" />
      <p v-if="repo.level === 'code'" class="gb-mono gb-dim">{{ place }}</p>
      <button v-if="here && repo.path !== '.'" type="button" class="gb-btn" data-size="small" @click="$emit('remove')"><LineIcon name="x" :size="16" />Remove the code</button>
      <p v-if="repo.level !== 'code'" class="gb-dim">{{ repo.level === 'issues' ? 'Its issues, to read offline. Not its code.' : 'Its name alone.' }}</p>
    </section>
    <section v-if="repo.copied">
      <h3>Copy on another forge</h3>
      <p>{{ repo.copied.problem ? `Behind: ${repo.copied.problem}` : repo.copied.sent_at ? `Up to date ${when(repo.copied.sent_at)}.` : 'Not filled yet.' }}</p>
    </section>
    <section>
      <h3>Issues</h3>
      <p>{{ said }}</p>
      <a v-if="repo.state === 'read' || repo.issues" class="gb-btn" data-size="small" :href="searchHref(`is:open ${within(repo.path)}`)"><LineIcon name="search" :size="16" />Search its issues</a>
    </section>
    <section v-if="trees.length">
      <h3>Worktrees</h3>
      <TreeLine v-for="t in trees" :key="t.dir" :tree="t" :opening="opening === t.dir" :programs="programs" @open="$emit('tree', t, $event)" />
    </section>
  </aside>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import type { HomeCheckout, HomePrograms, HomeRepository } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import LevelBar from './LevelBar.vue';
import OpenButton from './OpenButton.vue';
import RepoTile from './RepoTile.vue';
import TreeLine from './TreeLine.vue';
import { kinds, tagsOf, type Kind } from './find';
import { searchHref, within } from './address';
import type { Choice, Way } from './opening';
import { sentence } from './words';
import { ago } from '@/work';

const props = defineProps<{ repo: HomeRepository; name: string; place: string; trees: HomeCheckout[]; ways: Choice[]; last?: HomeCheckout | undefined; programs: HomePrograms | null; gets: boolean; busy: boolean; opening: string }>();
defineEmits<{ back: []; open: [way: Way]; own: []; settings: []; get: []; branch: []; run: []; fork: []; kind: [kind: string]; remove: []; tag: [tag: string]; tree: [tree: HomeCheckout, way: Way] }>();
const head = ref<HTMLElement | null>(null);
defineExpose({ focus: () => head.value?.focus() });
const when = (at: string) => ago(at).replace(/^\d.*/, '$& ago');
const guess = computed(() => (props.repo.about?.yours ? 'What git-board guesses' : `${kinds[props.repo.about?.kind as Kind] ?? 'Not known'}, a guess`));
const here = computed(() => props.repo.level === 'code' && props.repo.state !== 'broken');
const tags = computed(() => tagsOf(props.repo).slice(0, 12));
const said = computed(() => {
  const r = props.repo;
  if (r.state === 'reading') return 'Reading.';
  if (r.state !== 'read' && !r.issues) return 'None read here.';
  return [`${r.open} open`, r.yours && `${r.yours} wait for you`, r.anyone && `${r.anyone} for anyone`].filter(Boolean).join(', ') + '.';
});
</script>
