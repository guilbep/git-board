<!-- A worktree for a branch. The command is read before it runs. -->
<template>
  <dialog ref="box" class="gb gb-dialog lib-dialog" aria-labelledby="lib-worktree" @close="$emit('close')">
    <form @submit.prevent="go">
      <h2 id="lib-worktree">New worktree of {{ name }}</h2>
      <div class="gb-field">
        <label for="lib-branch">Branch</label>
        <input id="lib-branch" v-model="branch" type="text" autocomplete="off" spellcheck="false" placeholder="28-read-files" required @input="tree = null" />
        <small>A new one, or one that is there. It gets a folder of its own.</small>
      </div>
      <div v-if="tree" class="gb-note">
        <strong>{{ tree.terminal ? 'This runs in your terminal' : 'This runs' }}</strong>
        <span class="gb-mono lib-command">{{ tree.command.join(' ') }}</span>
      </div>
      <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
      <footer>
        <button type="button" class="gb-btn" @click="box?.close()">Cancel</button>
        <button type="submit" class="gb-btn" data-tone="main" :disabled="busy">{{ tree ? 'Make it' : 'Show the command' }}</button>
      </footer>
    </form>
  </dialog>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { newWorktree, type HomeRepository, type HomeTree } from '@/api/home';
import { useAct } from './act';

const props = defineProps<{ repo: HomeRepository; name: string; branch?: string }>();
const emit = defineEmits<{ close: []; done: [said: string] }>();
const box = ref<HTMLDialogElement | null>(null);
const branch = ref(props.branch ?? '');
const tree = ref<HomeTree | null>(null);
const { busy, error, act } = useAct();
const { path } = props.repo;
const { name } = props;
const go = () =>
  act(async () => {
    const asked = branch.value;
    const got = await newWorktree(path, asked, !!tree.value);
    if (!tree.value) {
      if (asked === branch.value) tree.value = got;
      return;
    }
    emit('done', got.terminal ? `${got.command[0]} runs in your terminal` : `${asked} has its worktree`);
    box.value?.close();
  });
onMounted(() => box.value?.showModal());
</script>
