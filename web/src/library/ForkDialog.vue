<!-- A fork: home says that it writes on the forge, and where, before it does. -->
<template>
  <dialog ref="box" class="gb gb-dialog lib-dialog" aria-labelledby="lib-fork" @close="$emit('close')">
    <h2 id="lib-fork">Fork {{ name }}</h2>
    <p v-if="!look && !error" role="status">Asking who you are on its forge.</p>
    <template v-else-if="look">
      <p>This makes <span class="gb-mono">{{ look.to }}</span>, a copy of <span class="gb-mono">{{ look.from }}</span> in your own account. Then its code comes to this computer.</p>
      <p class="gb-note" data-needs><strong>This writes on {{ look.to.split('/')[0] }}</strong>Others can see the fork there when they can see {{ name }}.</p>
    </template>
    <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
    <footer>
      <button type="button" class="gb-btn" @click="box?.close()">Cancel</button>
      <button v-if="look" type="button" class="gb-btn" data-tone="main" :disabled="busy" @click="go">Fork it</button>
    </footer>
  </dialog>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { forkRepository, type HomeRepository } from '@/api/home';
import { useAct } from './act';

const props = defineProps<{ repo: HomeRepository; name: string }>();
const emit = defineEmits<{ close: []; done: [] }>();
const box = ref<HTMLDialogElement | null>(null);
const look = ref<{ from: string; to: string } | null>(null);
const { busy, error, act } = useAct();
const { path } = props.repo;
const go = () =>
  act(async () => {
    await forkRepository(path, true);
    emit('done');
    box.value?.close();
  });
onMounted(() => {
  box.value?.showModal();
  void act(async () => void (look.value = await forkRepository(path)));
});
</script>
