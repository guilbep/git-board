// whenSeen calls once, when the element comes on the screen: what a long page
// asks for below its first screen waits until somebody looks there. It has to
// stay there for a moment: while the page still loads, all of it is high up.
import { onBeforeUnmount, watch, type Ref } from 'vue';

export function whenSeen(el: Ref<Element | null>, then: () => void): void {
  let o: IntersectionObserver | undefined;
  let wait: ReturnType<typeof setTimeout> | undefined;
  const stop = watch(el, (e) => {
    o?.disconnect();
    if (!e) return;
    o = new IntersectionObserver((seen) => {
      clearTimeout(wait);
      if (!seen.at(-1)?.isIntersecting) return;
      wait = setTimeout(() => {
        o?.disconnect();
        stop();
        then();
      }, 250);
    });
    o.observe(e);
  }, { immediate: true, flush: 'post' });
  onBeforeUnmount(() => {
    clearTimeout(wait);
    o?.disconnect();
  });
}
