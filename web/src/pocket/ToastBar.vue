<!-- What was just done, for as long as it can be undone. -->
<template>
  <div class="pk-toast" role="status"><template v-if="toast"><span><PkIcon :name="toast.icon" :size="20" />{{ toast.word }}</span><button type="button" class="pk-round" aria-label="Undo" @click="undo"><PkIcon name="undo" /></button></template></div>
</template>

<script setup lang="ts">
import { toast, undo } from './acts.ts';
import PkIcon from './PkIcon.vue';
</script>
