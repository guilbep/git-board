<!-- The bar every section tab ends with: the state (as the raw editor's
     chip reads it), Discard, Save — sticky, so it stays in reach however
     far the form scrolls. -->
<template>
  <div class="csb" role="toolbar" :aria-label="`Save the ${section}`">
    <span v-if="error" class="gb-alert gb-alert-danger csb-err" role="alert">{{ error }}</span>
    <span v-else-if="conflict" class="gb-alert gb-alert-warning csb-err" role="alert">
      The file changed since you opened it.
      <button type="button" class="gb-linkbtn" @click="$emit('reload')">Reload (your draft is dropped)</button>
      or <button type="button" class="gb-linkbtn" @click="$emit('overwrite')">save yours over it</button>
    </span>
    <span v-else-if="saved && !dirty" class="csb-state csb-ok" role="status">Saved.</span>
    <span v-else-if="state" class="csb-state" :class="dirty ? 'csb-dirty' : 'csb-ok'" role="status">{{ state }}</span>
    <span class="gb-grow" />
    <button v-if="dirty" type="button" class="gb-linkbtn" @click="$emit('discard')">Discard changes</button>
    <!-- a disabled Save says why, in words a touch screen shows too -->
    <span v-if="!saving && (!dirty || !valid)" :id="`csb-why-${section}`" class="csb-why">{{ !dirty ? 'No change to save' : 'Fix what is marked to save' }}</span>
    <button
      type="button"
      class="gb-btn gb-btn-primary gb-btn-sm"
      :disabled="!dirty || saving || !valid"
      :aria-describedby="!saving && (!dirty || !valid) ? `csb-why-${section}` : undefined"
      @click="$emit('save')"
    >
      {{ saving ? 'Saving…' : 'Save' }}
    </button>
  </div>
</template>

<script setup lang="ts">
defineProps<{
  section: string;
  dirty: boolean;
  saving?: boolean;
  saved?: boolean;
  valid?: boolean; // the form's own check: false holds Save
  state?: string; // what the section holds, "5 fields · 3 views"
  error?: string; // the save's failure, when it isn't a conflict
  conflict?: boolean; // the file changed since the form read it
}>();

defineEmits<{ save: []; discard: []; reload: []; overwrite: [] }>();
</script>

<style scoped>
.csb { position: sticky; bottom: 0; z-index: 5; display: flex; align-items: center; gap: .75rem; flex-wrap: wrap; padding: .625rem 0; background: var(--bg); border-top: 1px solid var(--line); }
.csb .gb-linkbtn { font-size: .875rem; }
.gb-grow { flex: 1; }
.csb-why { font-size: .8125rem; color: var(--dim); }
.csb-state { font-size: .8125rem; font-weight: 700; padding: .25rem .625rem; border: 1px solid var(--line); color: var(--dim); border-radius: 6px; }
.csb-ok { color: var(--ink); border-color: var(--cool-bg); background: var(--cool-bg); }
.csb-dirty { color: var(--ink); border-color: var(--warm-bg); background: var(--warm-bg); }
.csb-err { flex-basis: 100%; margin: 0; }
.csb-err .gb-linkbtn { color: inherit; font-weight: 700; }
.gb-linkbtn:hover { border-color: var(--cool); }
.gb-linkbtn:disabled { background: var(--panel); color: var(--dim); }
</style>
