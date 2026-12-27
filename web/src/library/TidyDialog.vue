<!-- The worktrees whose work is on origin's main branch: those ticked go. -->
<template>
  <dialog ref="box" class="gb gb-dialog lib-dialog" aria-labelledby="lib-tidy" @close="$emit('close')">
    <h2 id="lib-tidy">Tidy up</h2>
    <p v-if="!done && !error" role="status">Looking at your worktrees.</p>
    <p v-else-if="done && !done.length">No worktree is done. One is done when its commits are on origin’s main branch and nothing in it is uncommitted.</p>
    <template v-else-if="done">
      <p>The work of these is on origin’s main branch. Their folders are deleted, their branches stay.</p>
      <label v-for="d in done" :key="d.dir" class="lib-tick">
        <input v-model="ticked" type="checkbox" :value="d.dir" />
        <span><strong>{{ d.branch || d.dir }}</strong> <span class="gb-dim">{{ d.repository }}</span><span v-if="d.ignored.length" class="gb-sub">Deleted too, in no commit: <span class="gb-mono">{{ d.ignored.join(', ') }}</span></span></span>
      </label>
    </template>
    <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
    <footer>
      <button type="button" class="gb-btn" @click="box?.close()">{{ done?.length ? 'Keep them' : 'Close' }}</button>
      <button v-if="done?.length" type="button" class="gb-btn" data-tone="needs" :disabled="busy || !ticked.length" @click="go">Remove {{ plural(ticked.length, 'worktree', 'worktrees') }}</button>
    </footer>
  </dialog>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { doneWorktrees, removeWorktrees, type HomeDone } from '@/api/home';
import { useAct } from './act';
import { plural } from './words';

const emit = defineEmits<{ close: []; done: [said: string] }>();
const box = ref<HTMLDialogElement | null>(null);
const done = ref<HomeDone[] | null>(null);
const ticked = ref<string[]>([]);
const { busy, error, act } = useAct();
const go = () =>
  act(async () => {
    const { worktrees } = await removeWorktrees(ticked.value);
    emit('done', `${plural(worktrees.length, 'worktree', 'worktrees')} removed`);
    box.value?.close();
  });
onMounted(() => {
  box.value?.showModal();
  void act(async () => {
    done.value = (await doneWorktrees()).worktrees;
    ticked.value = done.value.filter((d) => !d.ignored.length).map((d) => d.dir);
  });
});
</script>
