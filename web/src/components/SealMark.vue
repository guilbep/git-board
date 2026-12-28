<!-- Who signed a change, beside its author: "signed", or why its signature
     does not say so. A decision without one says "not signed"; a comment
     without one says nothing. -->
<template>
  <span v-if="mark" class="gb-time gb-seal" :class="`gb-seal-${mark.state}`" :title="mark.why" :data-seal="mark.state"><GbIcon v-if="mark.icon" :name="mark.icon" small /> {{ mark.text }}</span>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import type { IssueEvent } from '@/api';
import GbIcon from '@/components/GbIcon.vue';
import { sealMark } from '@/seal';

const props = defineProps<{ event: IssueEvent }>();
const mark = computed(() => sealMark(props.event));
</script>
