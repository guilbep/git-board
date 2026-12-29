// A long list's rows, windowed: past LONG rows loaded, a table renders
// those on screen and a screen's worth around them, spacers holding the
// height of the rest (the board page's 20,000 issues load a page at a
// time, and a reader who scrolls far would otherwise grow the DOM a page
// at a time too). Rows are about one height: the average measured.
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';

export const LONG = 300;

// windowRange is the rows to render: all of a short list; else those
// within a screen above and below the viewport. top: the list's top,
// relative to the viewport; pure, node runs windowrows.test.ts on it.
export function windowRange(count: number, top: number, viewport: number, rowHeight: number): [number, number] {
  if (count <= LONG) return [0, count];
  const first = Math.floor(-top / rowHeight);
  const shown = Math.ceil(viewport / rowHeight);
  const start = Math.max(0, Math.min(count, first - shown));
  const end = Math.max(start, Math.min(count, first + 2 * shown));
  return [start, end];
}

// useScroll is a tick that moves with any scroll (the window's, a table's
// own box's: a capturing listener hears both) and the window's size, once
// a frame at most: what windowRange reads the positions on
export function useScroll() {
  const tick = ref(0);
  let frame = 0;
  const on = () => {
    if (frame) return;
    frame = requestAnimationFrame(() => {
      frame = 0;
      tick.value++;
    });
  };
  onMounted(() => {
    document.addEventListener('scroll', on, { capture: true, passive: true });
    window.addEventListener('resize', on, { passive: true });
  });
  onBeforeUnmount(() => {
    document.removeEventListener('scroll', on, { capture: true });
    window.removeEventListener('resize', on);
    cancelAnimationFrame(frame);
  });
  return tick;
}

// useFirstRows is how many rows a table that opens draws: a screen of them,
// then, once those are painted, some more at a time to all of them (LONG). A
// slow phone took half a second for the 90 rows below its screen before it
// showed the ten on it. The rest has its height meanwhile (a spacer). On a
// phone alone (the styles' 48rem): the columns are as wide as the rows drawn
// ask, and the ones that move as more come are past its edge; a wide screen
// would show them move, and draws every row at once.
const STEP = 40;
export function useFirstRows(rowHeight: number, shows: () => boolean) {
  const rows = ref(window.matchMedia('(min-width: 48rem)').matches ? Infinity : Math.ceil(window.innerHeight / rowHeight));
  if (rows.value === Infinity) return rows;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let frame = 0;
  const more = () => {
    rows.value = rows.value + STEP < LONG ? rows.value + STEP : Infinity;
    if (rows.value < LONG) next();
  };
  // after the paint: a frame, and what follows it. A tab in the background has no frame
  const next = () => {
    if (document.hidden) timer = setTimeout(more);
    else frame = requestAnimationFrame(() => (timer = setTimeout(more)));
  };
  const stop = watch(shows, (yes) => {
    if (!yes) return;
    next();
    queueMicrotask(() => stop());
  }, { immediate: true, flush: 'post' });
  onBeforeUnmount(() => {
    clearTimeout(timer);
    cancelAnimationFrame(frame);
  });
  return rows;
}
