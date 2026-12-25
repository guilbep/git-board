// A page's sync that asks before it sends (sending.ts): start runs it; a
// run of this page that ends in asks opens the question (SendDialog.vue),
// and the answer starts the run again, confirmed, or only receiving. A
// run another tab started is not this page's to answer.
import { nextTick, reactive } from 'vue';
import { ApiError, confirmSync, message, startSync, type Sending, type SyncRequest, type SyncRun } from '@/api';
import { receiving } from '@/sending';

export type Answered = 'send' | 'receive' | 'again'; // again: the summary no longer held, and the server looks again
export interface Asks {
  run: (SyncRun & { sending: Sending }) | null; // the question open, null for none
  receive: SyncRequest | null; // what Only receive runs, null when it isn't offered
  again: boolean; // the summary before this one no longer held
  busy: boolean;
  error: string;
  start: (r: SyncRequest, o?: { receive?: boolean }) => Promise<SyncRun>;
  ended: (run: SyncRun) => boolean;
  answer: (how: 'send' | 'receive') => Promise<void>;
  cancel: () => void;
}

// started hears each run an answer started; canceled, a no.
export function useAsks(started: (run: SyncRun, how: Answered) => void, canceled: () => void = () => {}): Asks {
  let mine = '';
  let first: SyncRequest | null = null;
  let from: Element | null = null; // the button that started it: it gets the focus back
  const asks: Asks = reactive<Asks>({
    run: null,
    receive: null,
    again: false,
    busy: false,
    error: '',
    async start(r, o = {}) {
      first = r;
      from = document.activeElement;
      asks.receive = o.receive === false ? null : receiving(r);
      asks.again = false;
      const run = await startSync(r);
      mine = run.id;
      return run;
    },
    // ended opens the question when this page's run asks one, once
    ended(run) {
      if (run.state !== 'asks' || !run.sending || run.id !== mine) return false;
      mine = '';
      asks.error = '';
      asks.run = { ...run, sending: run.sending };
      return true;
    },
    async answer(how) {
      if (!asks.run || !first || asks.busy) return;
      asks.busy = true;
      asks.error = '';
      try {
        let now: Answered = how;
        let run: SyncRun;
        try {
          run = how === 'receive' && asks.receive ? await startSync(asks.receive) : await confirmSync(asks.run.sending.id);
        } catch (e) {
          // used in another tab, too old, or the server started again:
          // nothing was sent, and it looks again
          if (!(e instanceof ApiError) || e.code !== 'ask') throw e;
          run = await startSync(first);
          now = 'again';
        }
        asks.again = now === 'again';
        mine = run.id;
        asks.run = null;
        started(run, now);
      } catch (e) {
        asks.error = message(e); // the question stays: another sync runs, say
      } finally {
        asks.busy = false;
      }
    },
    cancel() {
      if (!asks.run || asks.busy) return;
      asks.run = null;
      canceled();
      // past the page's own update, which enables the button again
      void nextTick(() => from instanceof HTMLElement && from.focus());
    },
  });
  return asks;
}
