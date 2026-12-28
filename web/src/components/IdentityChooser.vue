<!-- Choose who you are: comments, edits and new issues are signed with a
     person of git-board's. Adopting one sets board.me in git's config. -->
<template>
  <section class="gb-statecard gb-me-choose" aria-labelledby="choose-me">
    <h3 id="choose-me" class="h5">Choose who you are</h3>
    <p>Comments, edits and new issues are signed with a person of git-board's. Pick yours to start writing.</p>
    <fieldset v-if="people.length" class="gb-pick">
      <legend class="gb-hint">People in this repository</legend>
      <label v-for="p in shownPeople" :key="p.id" class="gb-pick-row">
        <input v-model="picked" type="radio" name="me" :value="p.id" />
        <span><b>{{ p.name }}</b><br /><span class="gb-hint">{{ p.login || p.id.slice(0, 7) }}</span></span>
      </label>
      <button v-if="people.length > 5 && !all" type="button" class="gb-linkbtn" @click="all = true">Show all {{ people.length }} identities</button>
    </fieldset>
    <button v-if="people.length" type="button" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="!picked || busy" @click="adopt">This is me</button>

    <div class="gb-me-new">
      <p><b>{{ people.length ? 'Not in the list? Create yours' : 'Create yours' }}</b></p>
      <form class="gb-me-form" @submit.prevent="create">
        <label class="gb-label" for="me-name">Name</label>
        <input id="me-name" v-model="name" class="gb-input" autocomplete="name" required />
        <label class="gb-label" for="me-email">Email</label>
        <input id="me-email" v-model="email" class="gb-input" type="email" autocomplete="email" />
        <button type="submit" class="gb-btn gb-btn-sm" :disabled="!name.trim() || busy">Create and use</button>
      </form>
    </div>
    <p v-if="error" class="gb-hint" role="alert"><b>Not saved.</b> {{ error }}</p>
    <p class="gb-hint">Saved for this repository as <code>board.me</code>, in its git config.</p>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { setMe } from '@/api';
import { message } from '@/issue';
import { me, people as everyone } from '@/me';

const picked = ref('');
const name = ref('');
const email = ref('');
const busy = ref(false);
const error = ref('');
const all = ref(false);

const people = computed(() => everyone.value);
const shownPeople = computed(() => (all.value ? people.value : people.value.slice(0, 5)));

async function run(fn: () => ReturnType<typeof setMe>) {
  busy.value = true;
  error.value = '';
  try {
    me.value = await fn();
  } catch (e) {
    error.value = message(e);
  } finally {
    busy.value = false;
  }
}

const adopt = () => run(() => setMe({ id: picked.value }));
const create = () => run(() => setMe({ name: name.value, email: email.value }));
</script>

<style scoped>
.gb-me-choose { display: grid; gap: .75rem; padding: 1.25rem; border: 1px solid var(--edge); border-radius: 12px; }
.gb-me-choose h3 { margin: 0; }
.gb-me-choose p { margin: 0; }
.gb-me-choose > .gb-btn { justify-self: start; }
.gb-pick { display: grid; gap: .5rem; margin: 0; padding: 0; border: 0; }
.gb-pick-row { display: flex; gap: .5rem; align-items: flex-start; cursor: pointer; }
.gb-pick-row input { margin-top: .3rem; accent-color: var(--cool); }
.gb-linkbtn { justify-self: start; cursor: pointer; font: inherit; display: inline-flex; align-items: center; gap: .375rem; min-height: 2rem; padding: 0 .625rem; border: 1px solid var(--line); border-radius: var(--radius); background: var(--bg); color: var(--ink); font-size: .875rem; font-weight: 600; line-height: 1.2; text-align: start; text-decoration: none; }
.gb-me-form { display: grid; gap: .375rem; margin-top: .5rem; max-width: 24rem; }
.gb-me-form .gb-btn { justify-self: start; margin-top: .5rem; }
.gb-linkbtn:hover { border-color: var(--cool); }
.gb-linkbtn:disabled { background: var(--panel); color: var(--dim); }
.gb-dialog .gb-me-choose { border: 0; }
.gb-start-step .gb-me-choose { border: 0; }
</style>
