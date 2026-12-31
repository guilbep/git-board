<!-- All one can do with an issue, in one press. -->
<template>
  <SheetBox :say="issue.title" @close="sheet = undefined">
    <b class="pk-sheet-title">{{ issue.title }}</b>
    <div class="pk-grid">
      <button v-for="a in all" :key="a.word" type="button" autofocus @click="run(a.go)"><i><PkIcon :name="a.icon" :size="26" /></i>{{ a.word }}</button>
      <a :href="forgeOf(issue.repo).web(issue.repo, issue.number, issue.pull)" target="_blank" rel="noopener" @click="sheet = undefined"><i><PkIcon name="forge" :size="26" /></i>{{ forgeOf(issue.repo).say.split('.')[0] }}</a>
    </div>
    <div v-if="kind" class="pk-owners" role="group" aria-label="Later"><button v-for="l in laters()" :key="l.word" type="button" @click="run(() => away(issue, l))"><PkIcon name="clock" :size="18" />{{ l.word }}</button></div>
    <div v-if="!issue.pull" class="pk-owners pk-steps" role="group" aria-label="Step"><button v-for="(l, n) in LANES" :key="l" type="button" :aria-pressed="stepped && laneOf(issue) === n" @click="run(() => toStep(issue, n))"><PkIcon :name="LANE_ICONS[n]!" :size="18" />{{ l }}</button></div>
  </SheetBox>
</template>

<script setup lang="ts">
import { computed } from 'vue';
import { LANE_ICONS, at, away, back, close, open, picked, sheet, toStep } from './acts.ts';
import { forgeOf } from './forges.ts';
import { LANES, isStep, laneOf, laters } from './now.ts';
import PkIcon, { type PkIconName } from './PkIcon.vue';
import { go, route } from './route.ts';
import SheetBox from './SheetBox.vue';
import { kindHere } from './state.ts';
import type { Issue } from './types.ts';

const props = defineProps<{ issue: Issue }>();
const kind = computed(() => kindHere(props.issue));
const stepped = computed(() => !props.issue.open || props.issue.labels.some(isStep));
const web = () => forgeOf(props.issue.repo).web(props.issue.repo, props.issue.number, props.issue.pull);
const share = async () => {
  if (navigator.share) await navigator.share({ title: props.issue.title, url: web() }).catch(() => {}); // closed without a choice
  else await navigator.clipboard.writeText(web());
};
const all = computed(() => {
  const i = props.issue;
  const list: { icon: PkIconName; word: string; go: () => unknown; if?: boolean }[] = [
    { icon: 'eye', word: 'Read', go: () => go(at(i, 'read')), if: i.pull },
    { icon: 'chat', word: 'Answer', go: () => go(at(i, 'answer')) },
    { icon: 'tag', word: 'Change', go: () => go(at(i, 'change')) },
    { icon: 'undo', word: 'Back', go: () => back(i), if: kind.value === 'later' },
    { icon: 'copy', word: 'Share', go: share },
    { icon: 'select', word: 'Select', go: () => (picked.value = new Set([i.key])), if: route.value[0] !== 'i' },
    { icon: 'check', word: 'Close', go: () => close(i), if: i.open && !i.pull },
    { icon: 'undo', word: 'Open again', go: () => open(i), if: !i.open && !i.pull },
  ];
  return list.filter((a) => a.if !== false);
});
function run(f: () => unknown) {
  sheet.value = undefined;
  void f();
}
</script>
