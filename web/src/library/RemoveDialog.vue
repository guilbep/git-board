<!-- Remove a clone's code: what is only on this computer stops it, by name. -->
<template>
  <dialog ref="box" class="gb gb-dialog lib-dialog" aria-labelledby="lib-remove" @close="$emit('close')">
    <h2 id="lib-remove">{{ look?.blocks.length ? `${name} can’t be removed yet` : `Remove the code of ${name}` }}</h2>
    <p v-if="!look && !error" role="status">Asking its origin what it has.</p>
    <template v-else-if="look?.blocks.length">
      <p>This is only on this computer, or in use. Nothing was removed.</p>
      <ul class="gb-note lib-lines" data-needs>
        <li v-for="b in look.blocks" :key="b.where + b.why"><input v-if="b.ref" v-model="ticked" type="checkbox" :value="b.ref" :aria-label="`Send ${b.where}`" /> <span v-if="b.where" class="gb-mono">{{ b.where }}</span> {{ b.where ? b.why : sentence(b.why) }}</li>
      </ul>
      <p v-if="look.blocks.some((b) => b.ref)">Tick a branch or a tag to send it to origin.{{ look.blocks.some((b) => b.main) ? ' The main branch goes straight to the others: tick it only if you mean that.' : '' }} Commit the rest yourself.</p>
      <p v-else>Commit or finish what you keep, then look again.</p>
    </template>
    <template v-else-if="look">
      <p>All its commits are on its origin. <span class="gb-mono">{{ look.dir }}</span> is deleted from this computer. Nothing changes on the forge.{{ look.stays ? ' Its issues stay, to read offline.' : '' }}</p>
      <div v-if="look.ignored.length" class="gb-note" data-needs>
        <strong>These are in no commit, and are deleted too</strong>
        <ul class="lib-lines"><li v-for="f in look.ignored" :key="f" class="gb-mono">{{ f }}</li></ul>
      </div>
    </template>
    <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
    <footer>
      <button type="button" class="gb-btn" @click="box?.close()">{{ look?.blocks.length ? 'Close' : 'Keep it' }}</button>
      <button v-if="look?.blocks.length" type="button" class="gb-btn" :data-tone="ticked.length ? undefined : 'main'" :disabled="busy" @click="see">Look again</button>
      <button v-if="look?.blocks.length && ticked.length" type="button" class="gb-btn" data-tone="main" :disabled="busy" @click="sendThem">{{ busy ? 'Sending' : `Send ${ticked.length}` }}</button>
      <button v-if="look && !look.blocks.length" type="button" class="gb-btn" data-tone="needs" :disabled="busy" @click="go">{{ busy ? 'Removing' : 'Remove the code' }}</button>
    </footer>
  </dialog>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { removeCode, sendRefs, type HomeDeclone, type HomeRepository } from '@/api/home';
import { useAct } from './act';
import { sentence } from './words';

const props = defineProps<{ repo: HomeRepository; name: string }>();
const emit = defineEmits<{ close: []; done: [said: string] }>();
const box = ref<HTMLDialogElement | null>(null);
const look = ref<HomeDeclone | null>(null);
const { busy, error, act } = useAct();
const { path } = props.repo; // the list behind can change
const { name } = props;
const ticked = ref<string[]>([]);
async function read() {
  look.value = await removeCode(path);
  ticked.value = look.value.blocks.flatMap((b) => (b.ref && !b.main ? [b.ref] : []));
}
const see = () => act(read);
const sendThem = () =>
  act(async () => {
    await sendRefs(path, ticked.value);
    await read();
  });
const go = () =>
  act(async () => {
    look.value = await removeCode(path, true);
    if (look.value.blocks.length) return; // it came since the look
    emit('done', `The code of ${name} is removed`);
    box.value?.close();
  });
onMounted(() => {
  box.value?.showModal();
  void see();
});
</script>
