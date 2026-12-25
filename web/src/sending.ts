// What a sync sends, before it sends it (docs/plans/121): a run that would
// write on a forge or on the GitHub Project ends in the state asks, with a
// summary, and the page asks (SendDialog.vue). The words are the server's
// (app/sendingwords.go), the command line's too: this only puts them in the
// page's own where they name a command (forPage). Pure: node runs
// sending.test.ts on it.
import { forPage } from './api/error.ts';
import type { Sending, SendingPlace, SyncPart, SyncRequest, SyncRun } from './api/types.ts';

const place = (p: SendingPlace): SendingPlace => ({ ...p, says: p.says.map(forPage), ...(p.note ? { note: forPage(p.note) } : {}) });

export interface Asked {
  unknown: string; // the whole question, when the server can't list what it sends
  places: SendingPlace[]; // where it goes, the git push last
  left: string[]; // what couldn't be read: nothing goes there
  only: string; // the parts it runs, when not every one
  details: boolean; // there is more to see than the counts
}

// askedOf is what the dialog shows of a run that asks.
export function askedOf(run: Pick<SyncRun, 'only'> & { sending: Pick<Sending, 'unknown' | 'words'> }): Asked {
  const { words, unknown } = run.sending;
  const places = [...words.places, ...(words.git ? [words.git] : [])].map(place);
  return {
    unknown: unknown ? forPage(words.question) : '',
    places,
    left: words.left.map(forPage),
    only: run.only?.length ? `Only: ${run.only.join(', ')}. The other parts are left for the next sync.` : '',
    details: places.some((p) => p.writes.length > 0 || !!p.note),
  };
}

const receives: SyncPart[] = ['pull-changes', 'pull-new'];

// receiving is the same request, only receiving: null when it has nothing
// to receive (its parts all send).
export function receiving(r: SyncRequest): SyncRequest | null {
  const { only, allow_create: _, ...rest } = r;
  if (!only) return { ...rest, way: 'pull' };
  const kept = only.filter((p) => receives.includes(p));
  return kept.length ? { ...rest, way: 'pull', only: kept } : null;
}

// lookingWords is what a button says while the server looks, before any
// question.
export const lookingWords = 'Looking at what this sends…';
