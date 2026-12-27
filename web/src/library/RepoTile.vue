<!-- The face of a repository: its own picture with its kind as a badge, else
     its kind's, else a plain one. -->
<template>
  <span class="gb-tile" :data-kind="own ? undefined : kind || 'none'" :data-size="large ? 'lg' : undefined" :title="kind ? kinds[kind] : undefined">
    <template v-if="own">
      <img :src="own" alt="" @error="own = ''" />
      <span v-if="kind" class="gb-badge" :data-kind="kind"><LineIcon :name="kind" :size="13" /></span>
    </template>
    <LineIcon v-else :name="kind || 'files'" :size="large ? 30 : 22" />
  </span>
</template>

<script lang="ts">
import { getIcon } from '@/api/home';

// each picture is asked for once
const asked = new Map<string, Promise<string>>();
function iconOf(path: string): Promise<string> {
  let icon = asked.get(path);
  if (!icon) {
    icon = getIcon(path).then((r) => r.icon, () => (asked.delete(path), ''));
    asked.set(path, icon);
  }
  return icon;
}
</script>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { HomeRepository } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import { kinds, type Kind } from './find';

const props = defineProps<{ repo: HomeRepository; large?: boolean }>();
const kind = computed(() => (props.repo.about?.kind ?? '') as Kind | '');
const own = ref('');
watch(
  () => [props.repo.path, props.repo.about?.icon] as const,
  async ([path, has], was) => {
    if (path !== was?.[0]) own.value = '';
    const icon = has ? await iconOf(path) : '';
    if (path === props.repo.path) own.value = icon;
  },
  { immediate: true },
);
</script>
