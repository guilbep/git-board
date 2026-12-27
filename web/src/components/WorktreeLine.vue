<!-- The issue's worktrees on this computer: who works there, and a button to
     open each in the person's own editor or terminal. With none, one makes
     it, after its command is read. A server elsewhere shows nothing here. -->
<template>
  <div v-if="programs" class="wl" role="group" aria-label="Worktrees">
    <p v-for="t in trees" :key="t.dir" class="wl-tree">
      <LineIcon name="branch" :size="16" /><span class="wl-name">{{ t.branch }}</span>
      <span v-if="t.agent || t.terminal" class="wl-who"><LineIcon name="agent" :size="16" />{{ t.agent || 'At work' }}</span>
      <span class="wl-acts">
        <button v-for="w in waysOf(t)" :key="w.with" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :aria-label="`Open ${t.branch} in ${w.name}`" :disabled="busy" @click="open(t.dir, w.with)"><LineIcon :name="w.icon" :size="16" />{{ w.name }}</button>
      </span>
    </p>
    <form v-if="asked" class="wl-new" @submit.prevent="make">
      <label :for="`wl-${id}`">Branch</label>
      <input :id="`wl-${id}`" v-model="branch" class="epfl-input" autocomplete="off" spellcheck="false" required @input="command = ''" />
      <code v-if="command" class="wl-command">{{ command }}</code>
      <span class="wl-acts">
        <button type="submit" class="epfl-btn epfl-btn-primary epfl-btn-sm" :disabled="busy">{{ command ? 'Make it' : 'Show the command' }}</button>
        <button type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" @click="asked = false">Cancel</button>
      </span>
    </form>
    <button v-else-if="!trees.length && !closed" type="button" class="epfl-btn epfl-btn-secondary epfl-btn-sm" :disabled="busy" @click="ask"><LineIcon name="branch" :size="16" />New worktree</button>
    <p v-if="said" class="gb-hint" role="status">{{ said }}</p>
    <p v-if="error" class="gb-save-error" role="alert">{{ error }}</p>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { getIssueBranches, message } from '@/api';
import type { HomeCheckout, HomeWith } from '@/api/home';
import { makeWorktree, openWorktree } from '@/api/worktrees';
import type { IconName } from '@/design/icons';
import LineIcon from '@/design/LineIcon.vue';
import { loadWorktrees, treesByIssue, useWorktrees, worktrees } from '@/worktrees';

const props = defineProps<{ id: string; closed: boolean }>();
useWorktrees();
const programs = computed(() => worktrees.value.programs);
const trees = computed(() => treesByIssue.value.get(props.id) ?? []);
const busy = ref(false);
const asked = ref(false);
const branch = ref('');
const command = ref('');
const said = ref('');
const error = ref('');

function waysOf(t: HomeCheckout): { with: HomeWith; name: string; icon: IconName }[] {
  const p = programs.value;
  if (!p || p.why) return [];
  const name = (of: { id: string; name: string }[], id: string) => of.find((x) => x.id === id)?.name;
  const [editor, terminal] = [name(p.editors, p.editor), name(p.terminals, p.terminal)];
  return [
    ...(editor ? [{ with: 'editor' as const, name: editor, icon: 'editor' as const }] : []),
    ...(terminal ? [{ with: 'terminal' as const, name: terminal, icon: 'terminal' as const }] : []),
    ...(t.terminal && terminal ? [{ with: 'agent' as const, name: 'Its agent', icon: 'agent' as const }] : []),
  ];
}
async function act(what: () => Promise<void>) {
  if (busy.value) return;
  busy.value = true;
  error.value = said.value = '';
  try {
    await what();
  } catch (e) {
    error.value = message(e);
  }
  busy.value = false;
}
const open = (dir: string, with_: HomeWith) => act(async () => void (await openWorktree(dir, with_)));
const ask = () =>
  act(async () => {
    branch.value = (await getIssueBranches(props.id)).next.suggested;
    command.value = '';
    asked.value = true;
  });
const make = () =>
  act(async () => {
    const got = await makeWorktree(branch.value, !!command.value);
    if (!command.value) return void (command.value = got.command.join(' '));
    asked.value = false;
    said.value = got.terminal ? `${got.command[0]} runs in your terminal.` : `The worktree is in ${got.dir}.`;
    await loadWorktrees();
  });
</script>

<style scoped>
.wl { display: grid; justify-items: start; gap: .5rem; margin-top: .75rem; }
.wl p { margin: 0; }
.wl-tree, .wl-new { display: flex; flex-wrap: wrap; align-items: center; gap: .375rem .625rem; width: 100%; font-size: var(--fs-sm); }
.wl-name, .wl-command { font-family: var(--font-mono); font-size: .8125rem; overflow-wrap: anywhere; }
.wl-command { flex: 1 0 100%; }
.wl-who { display: inline-flex; align-items: center; gap: .25rem; font-weight: var(--w-bold); }
.wl-acts { display: flex; flex-wrap: wrap; gap: .375rem; }
.wl-acts .epfl-btn, .wl > .epfl-btn { display: inline-flex; align-items: center; gap: .375rem; }
.wl-new .epfl-input { flex: 1 1 14rem; }
</style>
