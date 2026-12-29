<!-- What was written here and GitHub does not have yet. -->
<template>
  <h1 class="gb-h1">Not sent</h1>
  <div v-if="!waiting.length" class="gb-empty"><strong>All you wrote is on GitHub.</strong></div>
  <template v-else>
    <p>These are only on this phone. They go to GitHub by themselves when it is online and this page is open.</p>
    <ul class="pk-rows">
      <li v-for="w in waiting" :key="w.id" class="pk-comment">
        <p><b>{{ w.kind === 'new' ? 'New issue' : w.kind === 'comment' ? 'Comment' : w.open ? 'Open again' : 'Close' }}</b> <span class="gb-mono">{{ w.repo }}<template v-if="w.kind !== 'new'">#{{ w.number }}</template></span></p>
        <p v-if="w.kind === 'new'">{{ w.title }}</p>
        <p v-if="w.kind !== 'state' && w.body" class="pk-plain">{{ w.body }}</p>
        <p v-if="w.error" class="gb-note" data-needs><strong>GitHub did not take it.</strong> {{ w.error }}</p>
        <div class="pk-acts">
          <button v-if="removing !== w.id" type="button" class="gb-btn" data-size="small" :disabled="sending === w.id" @click="removing = w.id">Remove</button>
          <template v-else>
            <button type="button" class="gb-btn" data-size="small" data-tone="needs" :disabled="sending === w.id" @click="take(w.id)">Remove it for good</button>
            <button type="button" class="gb-btn" data-size="small" @click="removing = ''">Keep it</button>
          </template>
        </div>
      </li>
    </ul>
    <div class="pk-acts">
      <button type="button" class="gb-btn" data-tone="main" :disabled="!online || !!busy" @click="refresh()">Send now</button>
      <button type="button" class="gb-btn" @click="saveCopy">Save a copy</button>
    </div>
  </template>
</template>

<script setup lang="ts">
import { ref } from 'vue';
import { busy, online, refresh, saveCopy, sending, take, waiting } from './state.ts';

const removing = ref('');
</script>
