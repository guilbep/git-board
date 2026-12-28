<!-- The account card, under the header's avatar (ADR 0023):
     who you are, your profile, switching who you write as, and how
     the app looks. Settings is the nav's cog; the shortcuts are the search
     field's ?; Sync's last check is Sync's tooltip. -->
<template>
  <div class="ac">
    <div class="ac-who">
      <GbAvatar class="ac-pic" :name="me.name" :src="me.avatar_url" dark />
      <p class="ac-name"><b>{{ me.name }}</b><code v-if="me.login && me.login !== me.name">{{ me.login }}</code></p>
    </div>
    <div class="ac-links">
      <router-link to="/settings/you" class="gb-btn gb-btn-sm" @click="emit('close')">Your profile</router-link>
      <button v-if="login" type="button" class="gb-btn gb-btn-sm" @click="logout">Log out</button>
      <router-link v-else :to="{ path: '/settings/you', hash: '#set-me' }" class="gb-btn gb-btn-sm" @click="emit('close')">Switch identity</router-link>
    </div>
    <div class="ac-look">
      <p id="ac-look" class="ac-label">Appearance</p>
      <LookPicker by="ac-look" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { logout, type ForgeLogin, type Person } from '@/api';
import LookPicker from '@/components/LookPicker.vue';
import GbAvatar from '@/components/GbAvatar.vue';

defineProps<{ me: Person; login?: ForgeLogin | undefined }>();
const emit = defineEmits<{ close: [] }>();
</script>

<style scoped>
.ac-who { display: flex; align-items: center; gap: .75rem; padding: 1rem; }
.ac-who .ac-pic { width: 2.75rem; height: 2.75rem; font-size: .875rem; }
.ac-name { display: flex; flex-direction: column; gap: .125rem; min-width: 0; margin: 0; }
.ac-name b { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ac-name code { color: var(--dim); font-size: .75rem; }
.ac-links { display: flex; gap: .5rem; padding: 0 1rem .875rem; }
.ac-links > * { flex: 1; justify-content: center; text-align: center; }
.ac-look { padding: .75rem 1rem 1rem; border-top: var(--border-w) solid var(--line); }
.ac-label { margin: 0 0 .5rem; color: var(--dim); font-weight: var(--w-bold); text-transform: none; letter-spacing: 0; font-size: .9375rem; }
</style>
