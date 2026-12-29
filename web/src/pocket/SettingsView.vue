<!-- The tokens, what this phone holds, and the way out. -->
<template>
  <h1 class="gb-h1">{{ logins.length ? 'Settings' : 'All your issues, offline too' }}</h1>
  <p v-if="!logins.length">Pocket keeps the issues of your GitHub organisations on this phone. You read and write with no network, and it sends once there is one. This page talks to GitHub only: no other server sees your token or your issues.</p>

  <section v-if="logins.length">
    <h2 class="gb-h2">Tokens</h2>
    <ul><li v-for="l in logins" :key="l.token" class="gb-line"><div>{{ l.login }}<span class="gb-dim">{{ [...repos.values()].filter((r) => r.login === l.login).length }} repositories</span></div></li></ul>
  </section>

  <form class="pk-form" @submit.prevent="add">
    <div class="gb-field" :data-wrong="wrong ? '' : undefined">
      <label for="pk-token">{{ logins.length ? 'Add a token, for another organisation' : 'Your GitHub token' }}</label>
      <input id="pk-token" v-model="token" type="password" autocomplete="off" autocapitalize="off" spellcheck="false" />
      <small v-if="wrong" role="alert">{{ wrong }}</small>
    </div>
    <div class="pk-acts">
      <button type="submit" class="gb-btn" data-tone="main" :disabled="!token.trim() || adding">{{ logins.length ? 'Add it' : 'Start' }}</button>
      <a class="gb-btn" :href="make" target="_blank" rel="noopener">Make a token on GitHub</a>
    </div>
  </form>
  <div class="gb-note">
    <strong>Give the token as little as you can</strong>
    A fine-grained token, with “Issues: read and write”. For pull requests, “Pull requests: read and write”, “Actions: read” and “Commit statuses: read” too. It never needs to write your code. It is for one organisation, so make one for each. It stays in this browser, where the other pages of {{ host }} could read it: this is a trial.
  </div>

  <section v-if="logins.length">
    <h2 class="gb-h2">On this phone</h2>
    <p>{{ issues.size }} issues of {{ repos.size }} repositories<template v-if="updated">, read {{ when(updated, true) }}</template>. {{ kept ? 'The browser keeps them for good.' : 'The browser may clear them to make room. Add this page to your home screen: it keeps them better there.' }}</p>
    <div class="pk-acts">
      <button type="button" class="gb-btn" @click="asking = !asking">Remove all from this phone</button>
    </div>
    <div v-if="asking" class="gb-note" data-needs>
      <template v-if="waiting.length"><strong>{{ waiting.length }} not sent</strong> They are only here. <a href="#/waiting">Send them or save a copy</a> first.</template>
      <template v-else><strong>Your issues stay on GitHub.</strong> This removes the copy and the tokens. <button type="button" class="gb-btn" data-tone="needs" @click="forget">Remove all</button></template>
    </div>
  </section>
  <p class="gb-dim">Version {{ version }}</p>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { when } from '@/when';
import { go } from './route.ts';
import { addLogin, forget, issues, kept, logins, repos, updated, waiting } from './state.ts';

const make = 'https://github.com/settings/personal-access-tokens/new?name=git-board+Pocket&description=Issues+on+my+phone&issues=write&pull_requests=write&statuses=read&actions=read';
const host = location.host;
const version = __VERSION__;
const token = ref('');
const wrong = ref('');
const adding = ref(false);
const asking = ref(false);

async function add() {
  wrong.value = '';
  adding.value = true;
  try {
    const first = !logins.value.length;
    await addLogin(token.value);
    token.value = '';
    if (first) go('#/');
  } catch (e) {
    wrong.value = e instanceof Error ? e.message : String(e);
  }
  adding.value = false;
}
</script>
