<!-- The one click for a bad login (7226651), in the header's pill and the
     Sync page's box: on a forge that logs in in the browser, the device
     flow in a dialog. Elsewhere, Settings › Sync, at the Tokens table. -->
<template>
  <button type="button" v-bind="$attrs" :title="title" @click="go"><slot /></button>
  <GbDialog v-if="login.device" v-model="open">
    <section class="gb-dialog" role="dialog" aria-modal="true" aria-labelledby="lf-title">
      <header class="gb-dialog-head">
        <h2 id="lf-title" class="h5">Log in with {{ kind }}</h2>
        <button type="button" class="gb-icon-btn" aria-label="Close" @click="open = false"><GbIcon name="close" /></button>
      </header>
      <div class="gb-dialog-body">
        <p v-if="error" class="epfl-alert epfl-alert-danger" role="alert">{{ error }}</p>
        <DeviceCode :dev="dev" :copied="copied" @copy="copyCode" />
      </div>
    </section>
  </GbDialog>
</template>

<script setup lang="ts">
import { computed, nextTick, ref } from 'vue';
import { useRouter } from 'vue-router';
import type { BadLogin } from '@/api';
import DeviceCode from '@/components/DeviceCode.vue';
import GbDialog from '@/components/GbDialog.vue';
import GbIcon from '@/components/GbIcon.vue';
import { useDeviceLogin } from '@/devicelogin';
import { blockWords } from '@/logins';

defineOptions({ inheritAttrs: false });
const props = defineProps<{ login: BadLogin }>();
// done: the server looks at the token again, and its sync event clears the login
const emit = defineEmits<{ done: [] }>();
const router = useRouter();
const open = ref(false);
const error = ref('');
const kind = computed(() => ({ github: 'GitHub', gitlab: 'GitLab' })[props.login.kind] ?? props.login.kind);
const title = computed(() => `${blockWords(props.login)} (forge ${props.login.forge}): log in again`);
const { dev, copied, start, copyCode } = useDeviceLogin(() => emit('done'));

async function go() {
  if (props.login.device) {
    open.value = true;
    error.value = await start(props.login.forge);
    return;
  }
  await router.push('/settings/sync');
  await nextTick();
  document.getElementById('tokens')?.scrollIntoView({ block: 'start' });
}
</script>
