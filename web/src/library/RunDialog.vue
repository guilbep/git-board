<!-- What the checkout's own files say starts, installs, builds and tests it.
     Each command is read before it runs, in the person's terminal. -->
<template>
  <dialog ref="box" class="gb gb-dialog lib-dialog" aria-labelledby="lib-run" @close="$emit('close')">
    <h2 id="lib-run">Run {{ name }}</h2>
    <p v-if="tree">In the worktree <span class="gb-mono">{{ tree.branch || tree.dir }}</span>.</p>
    <p v-if="!recipes && !error" role="status">Reading its files.</p>
    <p v-else-if="recipes && !recipes.length">Its files give no command that git-board knows. It reads Docker Compose, Makefile, package.json, uv, Poetry, Go and Cargo.</p>
    <template v-else-if="recipes">
      <p class="gb-dim">These run in your terminal. They are the code of this repository: run them if you trust it.</p>
      <ul class="lib-recipes">
        <li v-for="r in recipes" :key="r.id">
          <div>
            <strong>{{ sentence(r.what) }}</strong> <span v-if="r.in" class="gb-dim">in {{ r.in }}</span>
            <span class="gb-mono lib-command">{{ r.command.join(' ') }}</span>
            <span v-if="r.does" class="gb-dim gb-mono lib-command">{{ r.does }}</span>
          </div>
          <button type="button" class="gb-btn" :aria-label="`Run ${r.command.join(' ')}${r.in ? ` in ${r.in}` : ''}`" :disabled="busy" @click="run(r)">Run</button>
        </li>
      </ul>
    </template>
    <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
    <footer><button type="button" class="gb-btn" @click="box?.close()">Close</button></footer>
  </dialog>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { getRecipes, runRecipe, type HomeCheckout, type HomeRecipe, type HomeRepository } from '@/api/home';
import { useAct } from './act';
import { sentence } from './words';

const props = defineProps<{ repo: HomeRepository; name: string; tree?: HomeCheckout | undefined }>();
const emit = defineEmits<{ close: []; done: [said: string] }>();
const box = ref<HTMLDialogElement | null>(null);
const recipes = ref<HomeRecipe[] | null>(null);
const { busy, error, act } = useAct();
const { path } = props.repo;
const dir = props.tree?.dir ?? '';
const read = async () => void (recipes.value = (await getRecipes(path, dir)).recipes);
const run = (r: HomeRecipe) =>
  act(async () => {
    try {
      await runRecipe(path, dir, r.id);
    } catch (e) {
      await read(); // it can have changed since
      throw e;
    }
    emit('done', `${r.command.join(' ')} runs in your terminal`);
    box.value?.close();
  });
onMounted(() => {
  box.value?.showModal();
  void act(read);
});
</script>
