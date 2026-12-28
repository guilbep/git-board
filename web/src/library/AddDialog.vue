<!-- An organization, a group or an account to add. This looks at it: the
     page then says what adding it does, and asks. -->
<template>
  <dialog ref="box" class="gb gb-dialog lib-dialog" aria-labelledby="lib-add" @close="$emit('close')">
    <form @submit.prevent="go">
      <h2 id="lib-add">Add an organization</h2>
      <div class="gb-field">
        <label for="lib-org">Organization, group or account</label>
        <input id="lib-org" v-model="name" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="github.com/lab-a" required />
        <small>With its host. You see what this does before it is done.</small>
      </div>
      <div v-if="unknown" class="gb-field">
        <label for="lib-forge">What {{ host }} runs</label>
        <select id="lib-forge" v-model="kind" required>
          <option value="" disabled>Choose</option>
          <option value="github">GitHub</option>
          <option value="gitlab">GitLab</option>
          <option value="forgejo">Forgejo or Gitea</option>
        </select>
      </div>
      <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
      <footer>
        <button type="button" class="gb-btn" @click="box?.close()">Cancel</button>
        <button type="submit" class="gb-btn" data-tone="main" :disabled="busy">Look at it</button>
      </footer>
    </form>
  </dialog>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { lookAtOrganization } from '@/api/home';
import { useAct } from './act';

const emit = defineEmits<{ close: []; done: [] }>();
const box = ref<HTMLDialogElement | null>(null);
const name = ref('');
const kind = ref('');
const { busy, error, act } = useAct();
const host = computed(() => name.value.trim().replace(/^https?:\/\//, '').split('/')[0]?.toLowerCase() ?? '');
const unknown = computed(() => /[.:]/.test(host.value) && host.value !== 'github.com' && !host.value.split('.')[0]!.includes('gitlab'));
const go = () =>
  act(async () => {
    await lookAtOrganization(name.value, unknown.value ? kind.value : '');
    emit('done');
    box.value?.close();
  });
onMounted(() => box.value?.showModal());
</script>
