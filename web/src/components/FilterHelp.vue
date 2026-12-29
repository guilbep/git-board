<!-- "How filtering works" (ADR 0023):
     what the panel's ticks do and what the Filter box's words
     mean, each word with Try, which writes it into the box. Opened by the
     filters panel's ?, the folded rail's, the one at the end of the Filter
     box, and the box's list. Never the app's shortcut list: that is ?. -->
<template>
  <!-- the panel floats on the page's top layer (a popover): the filters
       panel scrolls, and would cut it. The ? toggles it; Esc and a click
       outside close it, as the browser does for a popover -->
  <button ref="btn" type="button" :class="buttonClass ?? 'filters-help'" aria-label="How filtering works" title="How filtering works" aria-haspopup="dialog" :aria-expanded="open" :popovertarget="menuId">?</button>
  <div :id="menuId" ref="menu" popover="auto" class="fh-menu" :style="place">
    <component :is="FilterHelpText" v-if="FilterHelpText" @try="tryWord" @close="close" @here="open && focusTab()" />
  </div>
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, useId } from 'vue';
import { late } from '@/late';

const props = defineProps<{ buttonClass?: string; align?: 'left' | 'right' }>();
const emit = defineEmits<{ try: [term: string] }>();

const open = ref(false);
const { part: FilterHelpText } = late(() => import('@/components/FilterHelpText.vue'), () => open.value, 'filterhelp');
const btn = ref<HTMLButtonElement | null>(null);
const menu = ref<HTMLElement | null>(null);
const menuId = `fh-${useId()}`;
const close = () => menu.value?.hidePopover();
// under the ?, on the side the props say, 6px below; fixed: it floats
const place = ref<Record<string, string>>({});
function onBeforeToggle(e: Event) {
  if ((e as ToggleEvent).newState !== 'open' || !btn.value) return;
  const r = btn.value.getBoundingClientRect();
  place.value = props.align === 'right'
    ? { top: `${r.bottom + 6}px`, right: `${window.innerWidth - r.right}px`, left: 'auto' }
    : { top: `${r.bottom + 6}px`, left: `${r.left}px`, right: 'auto' };
}
// open: the focus to the selected tab; closed: back to the ?, then a Try
function onToggle(e: Event) {
  open.value = (e as ToggleEvent).newState === 'open';
  if (open.value) return focusTab();
  btn.value?.focus();
  tryPending();
}
onMounted(() => {
  menu.value?.addEventListener('beforetoggle', onBeforeToggle);
  menu.value?.addEventListener('toggle', onToggle);
});
onBeforeUnmount(() => {
  menu.value?.removeEventListener('beforetoggle', onBeforeToggle);
  menu.value?.removeEventListener('toggle', onToggle);
});
// the focus goes to the selected tab, so the arrows and Tab go on from there
function focusTab() {
  menu.value?.querySelector<HTMLElement>('[role=tab][aria-selected=true]')?.focus();
}
// Try closes the menu first and writes the word once it has hidden: the
// focus goes back to the ? as it hides, and the page focuses the Filter
// box on try, so that focus must come last (issue #91)
let pending: string | null = null;
function tryWord(term: string) {
  pending = term;
  close();
}
function tryPending() {
  if (pending === null) return;
  const term = pending;
  pending = null;
  emit('try', term);
}
defineExpose({ show: () => menu.value?.showPopover() });
</script>
