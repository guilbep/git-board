<!-- The face of a repository, as in git board home: its own picture with its
     kind as a badge, else its kind's, else a plain one. -->
<template>
  <span class="gb-tile" :data-kind="own ? undefined : kind || 'none'" :data-size="large ? 'lg' : undefined" aria-hidden="true">
    <template v-if="own">
      <img :src="own" alt="" @error="bad = own" />
      <span v-if="kind" class="gb-badge" :data-kind="kind"><PkIcon :name="kind" :size="13" /></span>
    </template>
    <PkIcon v-else :name="kind || 'files'" :size="large ? 30 : 22" />
  </span>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { kindOf } from './kind.ts';
import { pictureOf } from './pictures.ts';
import PkIcon from './PkIcon.vue';
import type { Repo } from './types.ts';

const props = defineProps<{ repo: Repo; large?: boolean }>();
const kind = computed(() => kindOf(props.repo.name, props.repo.about));
const bad = ref('');
const own = computed(() => {
  const src = pictureOf(props.repo.full).value;
  return src === bad.value ? '' : src;
});
</script>
