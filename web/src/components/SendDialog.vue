<!-- What a sync sends, asked before it sends (docs/plans/121): where it
     goes and who can read it there, how much, and each write under See the
     details. One dialog for the forge popover, Settings › Sync and the
     Start page; asks.ts holds its run and its answers, and the words are
     the command line's. Send sends what it shows and nothing newer. Only
     receive writes nothing on the forges. Cancel, Esc and the backdrop
     leave all as it is. It stays open when an answer is refused, saying
     why. -->
<template>
  <GbDialog v-model="asking" :persistent="asks.busy">
    <section v-if="shown" class="gb-dialog sd" role="dialog" aria-modal="true" aria-labelledby="sd-title">
      <header class="gb-dialog-head">
        <h2 id="sd-title">Send these changes?</h2>
        <button type="button" class="gb-icon-btn" aria-label="Close" :disabled="asks.busy" @click="asks.cancel()"><GbIcon name="close" /></button>
      </header>
      <div class="gb-dialog-body">
        <p v-if="asks.again" class="epfl-alert epfl-alert-warning" role="status">The summary before this one no longer held, and nothing was sent. This is what the sync sends now.</p>
        <p v-if="shown.unknown">{{ shown.unknown }}</p>
        <ul v-if="shown.places.length" class="sd-places">
          <li v-for="p in shown.places" :key="p.where">
            <span class="sd-where">{{ p.where }}<template v-if="p.readers"> · <b>{{ p.readers }}</b></template></span>
            <span v-for="s in p.says" :key="s" class="sd-says">{{ s }}</span>
            <template v-if="open">
              <ul v-if="p.writes.length" class="sd-writes">
                <li v-for="(w, i) in p.writes" :key="i">{{ w }}</li>
                <li v-if="p.more" class="gb-note">and {{ p.more.toLocaleString() }} more</li>
              </ul>
              <span v-if="p.note" class="gb-note">{{ p.note }}</span>
            </template>
          </li>
        </ul>
        <p v-for="l in shown.left" :key="l" class="epfl-alert epfl-alert-warning">{{ l }}</p>
        <p v-if="shown.only" class="gb-note">{{ shown.only }}</p>
        <p v-if="!shown.unknown" class="gb-note">Only this is sent. A change made since waits for the next sync.</p>
        <!-- a further question about some of the writes goes here -->
        <p v-if="asks.error" class="epfl-alert epfl-alert-danger" role="alert"><b>Not started.</b> {{ asks.error }}</p>
      </div>
      <footer class="gb-dialog-foot">
        <button v-if="shown.details" type="button" class="epfl-btn epfl-btn-secondary sd-more" :aria-expanded="open" @click="open = !open">{{ open ? 'Hide the details' : 'See the details' }}</button>
        <button type="button" class="epfl-btn epfl-btn-secondary" :disabled="asks.busy" @click="asks.cancel()">Cancel</button>
        <button v-if="asks.receive" type="button" class="epfl-btn epfl-btn-secondary" :disabled="asks.busy" @click="asks.answer('receive')">Only receive</button>
        <button type="button" class="epfl-btn epfl-btn-primary" :disabled="asks.busy" @click="asks.answer('send')">Send</button>
      </footer>
    </section>
  </GbDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import type { Asks } from '@/asks';
import { askedOf } from '@/sending';
import GbDialog from '@/components/GbDialog.vue';
import GbIcon from '@/components/GbIcon.vue';

const props = defineProps<{ asks: Asks }>();
const shown = computed(() => (props.asks.run ? askedOf(props.asks.run) : null));
const asking = computed({ get: () => !!props.asks.run, set: (on) => on || props.asks.cancel() });
const open = ref(false);
watch(() => props.asks.run, () => (open.value = false));
</script>

<style scoped>
.sd { width: min(42rem, calc(100vw - 2rem)); }
.sd p { margin: 0; }
.sd-places, .sd-writes { display: grid; margin: 0; padding: 0; list-style: none; overflow-wrap: anywhere; }
.sd-places { gap: 1rem; }
.sd-places > li { display: grid; gap: .25rem; padding-left: .75rem; border-left: 4px solid var(--border-strong); }
.sd-where::first-letter { text-transform: uppercase; }
.sd-says { font-size: .875rem; }
.sd-writes { gap: .375rem; margin-top: .25rem; font-size: .8125rem; line-height: 1.45; }
.sd .gb-dialog-foot { justify-content: flex-end; }
.sd .gb-dialog-foot .epfl-btn { padding-left: 1rem; padding-right: 1rem; } /* the four in one row, in a dialog 560px wide */
.sd-more { margin-right: auto; }
@media (max-width: 30rem) {
  .sd .gb-dialog-body, .sd .gb-dialog-foot { padding-left: 1rem; padding-right: 1rem; }
  .sd .gb-dialog-head { padding-left: 1rem; }
  .sd-more { margin-right: 0; }
  .sd .gb-dialog-foot .epfl-btn { flex: 1 1 40%; padding-left: .5rem; padding-right: .5rem; }
}
</style>
