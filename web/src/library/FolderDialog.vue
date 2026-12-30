<!-- The folder of home: where the repositories are, and where what is added
     goes. It says where before it is chosen. -->
<template>
  <dialog ref="box" class="gb gb-dialog lib-dialog" aria-labelledby="lib-folder" @close="$emit('close')">
    <form @submit.prevent="go">
      <h2 id="lib-folder">The folder of your repositories</h2>
      <div class="gb-field">
        <label for="lib-folder-path">Folder</label>
        <input id="lib-folder-path" v-model="path" class="gb-mono" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="~/git" required />
      </div>
      <div v-if="others.length" class="lib-chips" role="group" aria-label="Folders around it">
        <button v-for="o in others" :key="o" type="button" class="gb-chip gb-mono" :aria-pressed="o === path" @click="path = o">{{ o }}</button>
      </div>
      <div v-if="found" role="status">
        <p class="lib-goes"><LineIcon name="files" :size="18" /><span class="gb-mono">{{ tilde(found.folder, found.own) }}/<b>{{ sample }}</b></span></p>
        <p v-if="found.new" class="gb-dim">This folder is made.</p>
        <p v-if="found.inside" class="gb-note" data-needs>This is in the repository {{ tilde(found.inside, found.own) }}. What you add would go among its files.</p>
      </div>
      <p class="gb-dim">Nothing is moved. What is in the folder before stays there.</p>
      <p v-if="error || wrong" class="gb-note" data-needs role="alert">{{ error || wrong }}</p>
      <footer>
        <button type="button" class="gb-btn" @click="box?.close()">Cancel</button>
        <button type="submit" class="gb-btn" data-tone="main" :disabled="busy || !found">Use this folder</button>
      </footer>
    </form>
  </dialog>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { lookAtFolder, moveHome, type HomeFolder } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import { useAct } from './act';
import { tilde } from './place';

const props = defineProps<{ now: HomeFolder; sample: string }>();
const emit = defineEmits<{ close: []; done: [] }>();
const box = ref<HTMLDialogElement | null>(null);
const others = props.now.others.map((o) => tilde(o, props.now.own));
const path = ref(others[0] ?? tilde(props.now.folder, props.now.own));
const found = ref<HomeFolder | null>(null);
const wrong = ref('');
const { busy, error, act } = useAct();
let timer = 0;
let last = 0;
async function look(text: string) {
  const mine = ++last;
  try {
    const f = await lookAtFolder(text);
    if (mine === last) [found.value, wrong.value] = [f, ''];
  } catch (e) {
    if (mine === last) wrong.value = e instanceof Error ? e.message : String(e);
  }
}
watch(
  path,
  (text, before) => {
    clearTimeout(timer);
    last++;
    found.value = null;
    wrong.value = error.value = '';
    if (text.trim()) timer = window.setTimeout(() => void look(text.trim()), before === undefined ? 0 : 250);
  },
  { immediate: true },
);
const go = () =>
  act(async () => {
    await moveHome(path.value.trim());
    emit('done');
    box.value?.close();
  });
onMounted(() => box.value?.showModal());
onBeforeUnmount(() => clearTimeout(timer));
</script>
