<!-- A login in the browser as it goes (devicelogin.ts): the code to type,
     then the outcome. -->
<template>
  <div v-if="dev && dev.state !== 'none'" class="ft-device" role="status" data-testid="device">
    <template v-if="dev.state === 'waiting'">
      <p>Open <a :href="dev.verification_uri" target="_blank" rel="noopener">{{ dev.verification_uri }}</a> and type this code:</p>
      <p class="ft-code"><code>{{ dev.user_code }}</code> <button type="button" class="gb-linkbtn" @click="emit('copy')">{{ copied ? 'Copied' : 'Copy' }}</button></p>
      <p class="ft-note">This page waits for GitHub's answer<template v-if="dev.expires_at">, until {{ new Date(dev.expires_at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) }}</template>.</p>
    </template>
    <template v-else-if="dev.state === 'done'">
      <p class="gb-alert">
        Logged in: a token for {{ dev.login }} is stored in git's credential helper.<template v-if="dev.docker"> Docker is logged in to {{ dev.docker }} as {{ dev.login }}: a release can push its images there.</template>
      </p>
      <p v-if="dev.docker_error" class="gb-alert gb-alert-danger">Docker was not logged in: {{ dev.docker_error }}</p>
    </template>
    <p v-else class="gb-alert gb-alert-danger">The login did not finish: {{ dev.error }}</p>
  </div>
</template>

<script setup lang="ts">
import type { DeviceLogin } from '@/api';

defineProps<{ dev: DeviceLogin | null; copied: boolean }>();
const emit = defineEmits<{ copy: [] }>();
</script>

<style scoped>
.ft-device { display: grid; gap: .5rem; padding: .75rem 1rem; border: 1px solid var(--edge); border-radius: 12px; }
.ft-device p { margin: 0; }
.ft-code code { font-size: 1.5rem; letter-spacing: .1em; }
.ft-note { font-size: .8125rem; color: var(--dim); }
.gb-linkbtn { cursor: pointer; font: inherit; display: inline-flex; align-items: center; gap: .375rem; min-height: 2rem; padding: 0 .625rem; border: 1px solid var(--line); border-radius: var(--radius); background: var(--bg); color: var(--ink); font-size: .875rem; font-weight: 600; line-height: 1.2; text-align: start; text-decoration: none; }
.gb-linkbtn:hover { border-color: var(--cool); }
.gb-linkbtn:disabled { background: var(--panel); color: var(--dim); }
</style>
