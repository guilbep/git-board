<!-- The editor and the terminal that Open uses: those that are installed. -->
<template>
  <dialog ref="box" class="gb gb-dialog lib-dialog" aria-labelledby="lib-programs" @close="$emit('close')">
    <h2 id="lib-programs">Open with</h2>
    <p v-if="programs.why">{{ programs.why }}</p>
    <template v-else>
      <div v-for="x in lists" :key="x.what" class="gb-field">
        <label :for="`lib-${x.what}`">{{ x.name }}</label>
        <select v-if="x.of.length" :id="`lib-${x.what}`" v-model="mine[x.what]">
          <option v-for="p in x.of" :key="p.id" :value="p.id">{{ p.name }}</option>
        </select>
        <small>{{ x.of.length ? 'Those found on this computer.' : `None that git-board knows is installed.` }}</small>
      </div>
    </template>
    <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
    <footer>
      <button type="button" class="gb-btn" @click="box?.close()">Close</button>
      <button v-if="!programs.why" type="button" class="gb-btn" data-tone="main" @click="save">Use these</button>
    </footer>
  </dialog>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue';
import { choosePrograms, type HomePrograms } from '@/api/home';

const props = defineProps<{ programs: HomePrograms }>();
const emit = defineEmits<{ close: []; chosen: [programs: HomePrograms] }>();
const box = ref<HTMLDialogElement | null>(null);
const mine = reactive({ editor: props.programs.editor, terminal: props.programs.terminal });
const error = ref('');
const lists = computed(() => [
  { what: 'editor' as const, name: 'Editor', of: props.programs.editors },
  { what: 'terminal' as const, name: 'Terminal', of: props.programs.terminals },
]);
async function save() {
  try {
    emit('chosen', await choosePrograms(mine.editor, mine.terminal));
    box.value?.close();
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e);
  }
}
onMounted(() => box.value?.showModal());
</script>
