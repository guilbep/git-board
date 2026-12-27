<!-- An act on an organization: what the server says of it, then a yes. -->
<template>
  <dialog ref="box" class="gb gb-dialog lib-dialog" aria-labelledby="lib-ask" @close="$emit('close')">
    <h2 id="lib-ask">{{ title }}</h2>
    <p v-if="asked">{{ asked.says }}</p>
    <p v-else-if="!error" role="status">Looking.</p>
    <details v-if="asked?.kept?.length"><summary>{{ plural(asked.kept.length, 'folder stays', 'folders stay') }}</summary><ul class="lib-lines"><li v-for="k in asked.kept" :key="k.path">{{ k.path }}: {{ k.why }}</li></ul></details>
    <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
    <footer>
      <button type="button" class="gb-btn" @click="box?.close()">{{ asked?.go === false ? 'Close' : 'Cancel' }}</button>
      <button v-if="asked && asked.go !== false" type="button" class="gb-btn" data-tone="main" :aria-busy="busy" @click="yes">{{ yesWord }}</button>
    </footer>
  </dialog>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useAct } from './act';
import { plural } from './words';

export interface Asked {
  says: string;
  kept?: { path: string; why: string }[];
  go?: boolean; // false: there is nothing to do
}
const props = defineProps<{ title: string; yesWord: string; look: () => Promise<Asked>; does: () => Promise<string> }>();
const emit = defineEmits<{ close: []; done: [said: string] }>();
const box = ref<HTMLDialogElement | null>(null);
const asked = ref<Asked | null>(null);
const { busy, error, act } = useAct();
const yes = () =>
  act(async () => {
    emit('done', await props.does());
    box.value?.close();
  });
onMounted(() => {
  box.value?.showModal();
  void act(async () => void (asked.value = await props.look()));
});
</script>
