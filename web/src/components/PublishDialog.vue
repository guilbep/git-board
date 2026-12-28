<!-- Publishing the security findings kept in this clone (ADR 0001, section 12): a
     person reads the whole text, then presses Publish. The words are the
     server's, the terminal's too. When the findings change meanwhile, the
     server refuses; the dialog then shows them as they are now, and says so. Cancel, Esc
     and the backdrop publish nothing. -->
<template>
  <GbDialog v-model="open" :persistent="busy">
    <section v-if="publishing" class="gb-dialog pd" role="dialog" aria-modal="true" aria-labelledby="pd-title">
      <header class="gb-dialog-head">
        <h2 id="pd-title">{{ publishing.question }}</h2>
        <button type="button" class="gb-icon-btn" aria-label="Close" :disabled="busy" @click="emit('cancel')"><GbIcon name="close" /></button>
      </header>
      <div class="gb-dialog-body">
        <p v-if="changed" class="epfl-alert epfl-alert-danger" role="alert"><b>Not published.</b> The findings changed. Read them again.</p>
        <p v-for="(w, i) in publishing.warnings" :key="w" :class="{ 'epfl-alert epfl-alert-warning': !i && publishing.open }">{{ w }}</p>
        <ul class="pd-entries" aria-label="What everyone will read">
          <li v-for="(e, i) in publishing.entries" :key="i">
            <span class="gb-hint">{{ e.by }}, {{ new Date(e.at).toLocaleString() }}</span>
            <pre>{{ plainHead(e.text) }}</pre>
            <span v-for="a in e.also ?? []" :key="a" class="gb-hint">{{ a }}</span>
          </li>
        </ul>
        <p v-if="error" class="epfl-alert epfl-alert-danger" role="alert"><b>Not published.</b> {{ error }}</p>
      </div>
      <footer class="gb-dialog-foot">
        <button type="button" class="epfl-btn epfl-btn-secondary" :disabled="busy" @click="emit('cancel')">Cancel</button>
        <button type="button" class="epfl-btn epfl-btn-primary" :disabled="busy || wait" @click="emit('publish')">Publish</button>
      </footer>
    </section>
  </GbDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { Publishing } from '@/api/cycletypes';
import { plainHead } from '@/cycleact';
import GbDialog from '@/components/GbDialog.vue';
import GbIcon from '@/components/GbIcon.vue';

const props = defineProps<{ publishing: Publishing | null; busy: boolean; error: string; changed: boolean }>();
const emit = defineEmits<{ cancel: []; publish: [] }>();
const open = computed({ get: () => !!props.publishing, set: (on) => on || emit('cancel') });
// a second click meant for the text before does not take the new one
const wait = ref(false);
watch(() => props.publishing?.shown, (_, was) => {
  if (!was || !props.changed) return;
  wait.value = true;
  setTimeout(() => (wait.value = false), 1000);
}, { flush: 'post' });
</script>

<style scoped>
.pd { width: min(42rem, calc(100vw - 2rem)); }
.pd p { margin: 0; }
.pd-entries { display: grid; gap: 1rem; margin: 0; padding: 0; list-style: none; }
.pd-entries > li { display: grid; gap: .25rem; min-width: 0; padding-left: .75rem; border-left: 4px solid var(--border-strong); }
.pd-entries pre { margin: 0; font: inherit; white-space: pre-wrap; overflow-wrap: anywhere; }
.pd .gb-dialog-foot { justify-content: flex-end; }
@media (max-width: 30rem) {
  .pd .gb-dialog-body, .pd .gb-dialog-foot { padding-left: 1rem; padding-right: 1rem; }
  .pd .gb-dialog-head { padding-left: 1rem; }
  .pd .gb-dialog-foot .epfl-btn { flex: 1 1 40%; }
}
</style>
