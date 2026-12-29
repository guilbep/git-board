<!-- The tokens, what this phone holds, and the way out. -->
<template>
  <h1 class="gb-h1">{{ logins.length ? 'Settings' : 'All your issues, offline too' }}</h1>
  <p v-if="!logins.length">Pocket keeps the issues of your organisations on GitHub and GitLab on this phone. You read and write with no network, and it sends once there is one. This page talks to them only: no other server sees your token or your issues.</p>

  <section v-if="logins.length">
    <h2 class="gb-h2">Tokens</h2>
    <ul><li v-for="l in logins" :key="l.token" class="gb-line"><div>{{ l.login }}<span class="gb-dim">{{ [...repos.values()].filter((r) => r.login === l.login).length }} repositories</span></div></li></ul>
  </section>

  <form class="pk-form" @submit.prevent="add">
    <div class="gb-field">
      <label for="pk-host">Where your issues are</label>
      <select id="pk-host" v-model="at"><option v-for="h in hosts" :key="h" :value="h">{{ forgeAt(h).say }}</option></select>
    </div>
    <div class="gb-field" :data-wrong="wrong ? '' : undefined">
      <label for="pk-token">{{ logins.length ? 'Add a token' : `Your ${forgeAt(at).say} token` }}</label>
      <input id="pk-token" v-model="token" type="password" autocomplete="off" autocapitalize="off" spellcheck="false" />
      <small v-if="wrong" role="alert">{{ wrong }}</small>
    </div>
    <div class="pk-acts">
      <button type="submit" class="gb-btn" data-tone="main" :disabled="!token.trim() || adding">{{ logins.length ? 'Add it' : 'Start' }}</button>
      <a class="gb-btn" :href="tokenPage(at)" target="_blank" rel="noopener">Make a token on {{ forgeAt(at).say }}</a>
    </div>
  </form>
  <div class="gb-note">
    <strong>Give the token as little as you can</strong>
<template v-if="at === 'github.com'">A fine-grained token, with “Issues: read and write”. For pull requests, “Pull requests: read and write”, “Actions: read” and “Commit statuses: read” too. It never needs to write your code. It is for one organisation, so make one for each.</template>
    <template v-else>It needs the scope “api”: GitLab has none for issues alone, so this token can change your code too. Give it a near end date.</template>
    It stays in this browser, where the other pages of {{ host }} could read it: this is a trial.
  </div>

  <section v-if="logins.length">
    <h2 class="gb-h2">On this phone</h2>
    <p>{{ issues.size }} issues of {{ repos.size }} repositories<template v-if="updated">, read {{ when(updated, true) }}</template>. {{ kept ? 'The browser keeps them for good.' : 'The browser may clear them to make room. Add this page to your home screen: it keeps them better there.' }}</p>
    <div class="pk-acts">
      <button type="button" class="gb-btn" @click="asking = !asking">Remove all from this phone</button>
    </div>
    <div v-if="asking" class="gb-note" data-needs>
      <template v-if="waiting.length"><strong>{{ waiting.length }} not sent</strong> They are only here. <a href="#/waiting">Send them or save a copy</a> first.</template>
      <template v-else><strong>Your issues stay where they are.</strong> This removes the copy and the tokens. <button type="button" class="gb-btn" data-tone="needs" @click="forget">Remove all</button></template>
    </div>
  </section>
  <p class="gb-dim">Version {{ version }}</p>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { when } from '@/when';
import { forgeAt, hosts, tokenPage } from './forges.ts';
import { go } from './route.ts';
import { addLogin, forget, issues, kept, logins, repos, updated, waiting } from './state.ts';

const host = location.host;
const version = __VERSION__;
const at = ref(hosts[0]!);
const token = ref('');
const wrong = ref('');
const adding = ref(false);
const asking = ref(false);

async function add() {
  wrong.value = '';
  adding.value = true;
  try {
    const first = !logins.value.length;
    await addLogin(at.value, token.value);
    token.value = '';
    if (first) go('#/');
  } catch (e) {
    wrong.value = e instanceof Error ? e.message : String(e);
  }
  adding.value = false;
}
</script>
