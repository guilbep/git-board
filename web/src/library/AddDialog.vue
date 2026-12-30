<!-- An organization, a group or an account to add, in one dialog: which one,
     what adding it does, and yes. -->
<template>
  <dialog ref="box" class="gb gb-dialog lib-dialog" aria-labelledby="lib-add" @close="$emit('close')">
    <section v-if="asked?.adding" ref="question" class="lib-step" role="group" tabindex="-1" aria-labelledby="lib-add">
      <h2 id="lib-add">Add {{ asked.place }}?</h2>
      <p>{{ asked.says }}</p>
      <details v-if="asked.adding.refused.length"><summary>{{ asked.adding.refused.length }} without a folder</summary><ul class="lib-lines"><li v-for="x in asked.adding.refused" :key="x">{{ x }}</li></ul></details>
      <p v-if="error" class="gb-note" data-needs role="alert">{{ error }}</p>
      <footer>
        <button type="button" class="gb-btn" @click="cancel">Cancel</button>
        <button type="button" class="gb-btn" data-tone="main" :disabled="busy" @click="add">Add it</button>
      </footer>
    </section>
    <section v-else-if="asked?.running" class="lib-step">
      <h2 id="lib-add">Looking at {{ asked.place }}</h2>
      <progress :max="asked.total || undefined" :value="asked.total ? asked.done : undefined" aria-labelledby="lib-add"></progress>
      <p class="gb-dim" role="status">{{ asked.total ? `${asked.done} of ${plural(asked.total, 'repository', 'repositories')}` : 'Nothing is written yet.' }}</p>
      <footer><button type="button" class="gb-btn" @click="cancel">Stop</button></footer>
    </section>
    <form v-else @submit.prevent="go">
      <h2 id="lib-add">Add an organization</h2>
      <div v-if="known.length" class="gb-field">
        <span id="lib-known">You have code of</span>
        <div class="lib-chips" role="group" aria-labelledby="lib-known">
          <button v-for="k in known" :key="k.place" type="button" class="gb-chip" :aria-pressed="place === k.place" @click="name = k.place">{{ k.place }} <small>{{ k.n }}</small></button>
        </div>
      </div>
      <div class="gb-field">
        <label for="lib-org">Organization, group or account</label>
        <input id="lib-org" ref="input" v-model="name" type="text" autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="github.com/lab-a" required />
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
      <div class="lib-goes">
        <LineIcon name="files" :size="18" /><span class="gb-mono">{{ tilde(folder.folder, folder.own) }}/<b>{{ place || 'github.com/lab-a' }}</b></span>
        <button type="button" class="gb-btn" data-size="small" @click="$emit('folder')">Change the folder</button>
      </div>
      <p v-if="folder.inside" class="gb-note" data-needs>This is in the repository {{ tilde(folder.inside, folder.own) }}. What you add would go among its files.</p>
      <p v-if="error || failed" class="gb-note" data-needs role="alert">{{ error || failed }}</p>
      <footer>
        <button type="button" class="gb-btn" @click="box?.close()">Cancel</button>
        <button type="submit" class="gb-btn" data-tone="main" :disabled="busy">Look at it</button>
      </footer>
    </form>
  </dialog>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import { addOrganization, lookAtOrganization, stopHome, type HomeFolder, type HomeJob } from '@/api/home';
import LineIcon from '@/design/LineIcon.vue';
import { useAct } from './act';
import { placeOf, tilde } from './place';
import { plural } from './words';

const props = defineProps<{ folder: HomeFolder; known: { place: string; n: number }[]; job: HomeJob | undefined }>();
const emit = defineEmits<{ close: []; done: []; folder: [] }>();
const box = ref<HTMLDialogElement | null>(null);
const question = ref<HTMLElement | null>(null);
const input = ref<HTMLInputElement | null>(null);
const name = ref('');
const kind = ref('');
const looks = ref(false); // the job is this dialog's look
const { busy, error, act } = useAct();
const place = computed(() => placeOf(name.value));
const host = computed(() => place.value.split('/')[0]!);
const unknown = computed(() => /[.:]/.test(host.value) && host.value !== 'github.com' && !host.value.split('.')[0]!.includes('gitlab'));
const asked = computed(() => (looks.value && props.job?.kind === 'look' ? props.job : undefined));
const failed = computed(() => (asked.value?.error && asked.value.error !== 'stopped' ? asked.value.error : ''));
const go = () =>
  act(async () => {
    await lookAtOrganization(place.value, unknown.value ? kind.value : '');
    looks.value = true;
    emit('done');
  });
const add = () =>
  act(async () => {
    await addOrganization(asked.value!.place);
    emit('done');
    box.value?.close();
  });
const cancel = () =>
  act(async () => {
    await stopHome();
    looks.value = false;
    emit('done');
    await nextTick();
    input.value?.focus();
  });
watch(() => !!asked.value?.adding, (is) => is && void nextTick(() => question.value?.focus()));
onMounted(() => {
  box.value?.showModal();
  input.value?.focus();
});
</script>
