<!-- A repository by its address: its code comes to its place in the folder. -->
<template>
  <dialog ref="box" class="gb gb-dialog lib-dialog" aria-labelledby="lib-clone" @close="$emit('close')">
    <form @submit.prevent="go">
      <h2 id="lib-clone">Get a repository</h2>
      <div class="gb-field">
        <label for="lib-address">Its address</label>
        <input id="lib-address" v-model="address" type="text" autocomplete="off" spellcheck="false" placeholder="github.com/lab-a/maps" required />
        <small>Paste the address of its page, or the one to clone.</small>
      </div>
      <p>It goes in <span class="gb-mono">{{ folder }}</span>, in a folder for its host and one for its organization. It uses your own git and your own login.</p>
      <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
      <footer>
        <button type="button" class="gb-btn" @click="box?.close()">Cancel</button>
        <button type="submit" class="gb-btn" data-tone="main" :disabled="busy">Get code</button>
      </footer>
    </form>
  </dialog>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { cloneRepository } from '@/api/home';
import { useAct } from './act';

defineProps<{ folder: string }>();
const emit = defineEmits<{ close: []; done: [] }>();
const box = ref<HTMLDialogElement | null>(null);
const address = ref('');
const { busy, error, act } = useAct();
const go = () =>
  act(async () => {
    await cloneRepository(address.value);
    emit('done');
    box.value?.close();
  });
onMounted(() => box.value?.showModal());
</script>
