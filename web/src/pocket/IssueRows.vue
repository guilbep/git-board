<!-- A list of issues: a row opens one. -->
<template>
  <ul class="pk-rows">
    <li v-for="i in shown" :key="i.key">
      <a class="gb-row pk-issue" :href="hrefOf(i)">
        <LineIcon :name="i.pull ? 'branch' : i.open ? 'inbox' : 'check'" />
        <div>
          <b>{{ i.title }}</b>
          <span class="gb-dim"><span class="gb-mono">{{ place ? i.repo + sayNumber(i.number) : sayNumber(i.number) }}</span> · {{ i.pull ? 'pull request, ' : '' }}{{ i.open ? 'open' : 'closed' }} · {{ when(i.updated) }}<template v-if="i.comments"> · {{ i.comments }} {{ i.comments === 1 ? 'comment' : 'comments' }}</template></span>
          <span v-if="asked.has(i.key)" class="gb-pill">Your review is asked</span>
          <span v-if="i.labels.length" class="pk-labels"><span v-for="l in i.labels.slice(0, 5)" :key="l.name" class="gb-tag">{{ l.name }}</span></span>
        </div>
      </a>
    </li>
  </ul>
  <button v-if="list.length > n" type="button" class="gb-btn pk-more" @click="n += 50">Show {{ Math.min(50, list.length - n) }} more of {{ list.length - n }}</button>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import LineIcon from '@/design/LineIcon.vue';
import { when } from '@/when';
import { hrefOf } from './route.ts';
import { asHere, asked } from './state.ts';
import { sayNumber, type Issue } from './types.ts';

const props = defineProps<{ list: Issue[]; place?: boolean }>(); // place: say the repository too
const n = ref(50);
const shown = computed(() => props.list.slice(0, n.value).map(asHere));
</script>
