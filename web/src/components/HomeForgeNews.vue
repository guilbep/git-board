<!-- What the forges' own lists have for you beside the boards (GitHub's
     notifications, GitLab's to-dos): reviews and pull requests, each a link.
     Read here, they stay unread there. -->
<template>
  <section v-if="rows.length || lists.length" aria-labelledby="home-forges">
    <h2 id="home-forges" class="h5" tabindex="-1">New for you on the forges <span class="home-n">{{ rows.length }}</span><button v-if="rows.length" type="button" class="gb-linkbtn home-all" @click="emit('read', rows)">Mark all as read</button></h2>
    <ul v-if="rows.length" class="home-rows">
      <li v-for="n in whole ? rows : rows.slice(0, 10)" :key="n.id" class="home-new">
        <a class="home-row" :href="safeHref(n.url)" target="_blank" rel="noopener noreferrer" @click="emit('read', [n])">
          <GbIcon name="external" small />
          <span class="home-main">
            <span class="home-title">{{ n.title }}</span>
            <span class="home-asked">{{ says(n) }}</span>
            <span class="home-meta"><span class="home-mono">{{ n.address }}</span></span>
          </span>
          <span class="gb-hint home-when">{{ ago(n.at) }}</span>
        </a>
        <button type="button" class="gb-icon-btn" :aria-label="`Mark as read: ${n.title}`" title="Mark as read" @click="emit('read', [n])"><GbIcon name="check" /></button>
      </li>
    </ul>
    <button v-if="!whole && rows.length > 10" type="button" class="gb-linkbtn home-more" @click="all">Show {{ rows.length - 10 }} more</button>
    <template v-for="l in lists" :key="l.host">
      <p v-if="l.problem" class="gb-hint home-list">The list of {{ l.host }} did not come: {{ l.problem }}.{{ Date.parse(l.read) > 0 && rows.length ? ` You see the one of ${ago(l.read).replace(/\d.*/, '$& ago')}.` : '' }}</p>
      <p v-if="l.others || l.cut" class="gb-hint home-list"><a :href="safeHref(l.url)" target="_blank" rel="noopener noreferrer">{{ l.cut ? 'More' : `${l.others} more` }} on {{ l.host }}</a>{{ l.cut ? ' than home reads' : ', in repositories of no organization here' }}</p>
    </template>
  </section>
</template>

<script setup lang="ts">
import { nextTick, ref } from 'vue';
import GbIcon from '@/components/GbIcon.vue';
import type { HomeForgeList, HomeNews } from '@/api/home';
import { safeHref } from '@/links';
import { ago } from '@/work';

defineProps<{ rows: HomeNews[]; lists: HomeForgeList[]; says: (n: HomeNews) => string }>();
const emit = defineEmits<{ read: [rows: HomeNews[]] }>();
const whole = ref(false);
async function all(e: MouseEvent) {
  const list = (e.currentTarget as HTMLElement).parentElement!;
  whole.value = true;
  await nextTick();
  list.querySelectorAll<HTMLElement>('li > a')[10]?.focus();
}
</script>
