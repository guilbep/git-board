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
      <p class="epfl-alert epfl-alert-success">
        Logged in: a token for {{ dev.login }} is stored in git's credential helper.<template v-if="dev.docker"> Docker is logged in to {{ dev.docker }} as {{ dev.login }}: a release can push its images there.</template>
      </p>
      <p v-if="dev.docker_error" class="epfl-alert epfl-alert-danger">Docker was not logged in: {{ dev.docker_error }}</p>
    </template>
    <p v-else class="epfl-alert epfl-alert-danger">The login did not finish: {{ dev.error }}</p>
  </div>
</template>

<script setup lang="ts">
import type { DeviceLogin } from '@/api';

defineProps<{ dev: DeviceLogin | null; copied: boolean }>();
const emit = defineEmits<{ copy: [] }>();
</script>

<style scoped>
.ft-device { display: grid; gap: .5rem; padding: .75rem 1rem; border: 1px solid var(--border-strong); }
.ft-device p { margin: 0; }
.ft-code code { font-size: 1.5rem; letter-spacing: .1em; }
.ft-note { font-size: .8125rem; color: var(--fg-muted); }
.gb-linkbtn { padding: 0; border: 0; background: none; color: var(--fg); text-decoration: underline; cursor: pointer; font: inherit; }
</style>
