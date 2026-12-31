<!-- Several rows at once: how many, and what to do with them. -->
<template>
  <div class="pk-dock" role="toolbar" aria-label="The chosen issues">
    <div class="pk-pick">
      <b role="status">{{ list.length }}</b>
      <button type="button" :disabled="!mine.length" @click="asks = 'later'"><PkIcon name="clock" />Later</button>
      <button type="button" :disabled="!list.length" @click="label"><PkIcon name="tag" />Label</button>
      <button type="button" :disabled="!ends.length" @click="end"><PkIcon name="check" />Close</button>
    </div>
    <button type="button" class="pk-plus" aria-label="Choose no more" @click="picked = undefined"><PkIcon name="x" :size="28" /></button>
  </div>
  <SheetBox v-if="asks" :say="asks === 'later' ? 'Later' : 'Label'" @close="asks = ''">
    <b class="pk-sheet-title">{{ asks === 'later' ? 'When do they come back?' : `A label for ${list.length}` }}</b>
    <div v-if="asks === 'later'" class="pk-owners pk-wrap"><button v-for="l in laters()" :key="l.word" type="button" @click="run(() => awayAll(mine, l))"><PkIcon name="clock" :size="18" />{{ l.word }}</button></div>
    <div v-else class="pk-owners pk-wrap"><button v-for="l in labels" :key="l.name" type="button" :aria-pressed="all(l.name)" @click="run(() => labelAll(list, l, !all(l.name)))"><i v-if="l.color" class="pk-dot" :style="{ background: `#${l.color}` }" />{{ l.name }}</button><p v-if="!labels.length" class="gb-dim">No label is on this phone for all of these repositories.</p></div>
  </SheetBox>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue';
import { awayAll, closeAll, labelAll, labelsOf, picked } from './acts.ts';
import { isStep, laters } from './now.ts';
import PkIcon from './PkIcon.vue';
import SheetBox from './SheetBox.vue';
import { here, kindHere } from './state.ts';
import type { Label } from './types.ts';

const list = computed(() => here.value.filter((i) => picked.value?.has(i.key)));
const mine = computed(() => list.value.filter(kindHere)); // only what is about you is on Now
const ends = computed(() => list.value.filter((i) => i.open && !i.pull));
const asks = ref<'' | 'later' | 'label'>('');
const labels = shallowRef<Label[]>([]);
// the labels that every repository of them has
async function label() {
  const by = await Promise.all([...new Set(list.value.map((i) => i.repo))].map(labelsOf));
  labels.value = (by[0] ?? []).filter((l) => !isStep(l) && by.every((x) => x.some((y) => y.name === l.name))).sort((a, b) => a.name.localeCompare(b.name));
  asks.value = 'label';
}
const all = (name: string) => list.value.every((i) => i.labels.some((l) => l.name === name));
function run(f: () => Promise<unknown>) {
  asks.value = '';
  void f();
  picked.value = undefined;
}
const end = () => run(() => closeAll(ends.value));
</script>
