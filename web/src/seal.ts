// What a change's signature says on the page. Pure, no "@/" imports: node
// runs seal.test.ts on it.
import type { IssueEvent, Seal } from './api/types.ts';

export interface SealMark {
  state: Seal['state'];
  text: string;
  why: string;
  icon?: 'key' | 'warn';
}

const deciding = ['plan:approve', 'plan:return', 'signoff:status', 'verify:return', 'spec:verdict', 'intent:criteria', 'security:look', 'security:state'];

// a change that decides something: the page says when it is not signed
export function decides(e: Pick<IssueEvent, 'kind' | 'meta' | 'added' | 'removed'>): boolean {
  if (e.kind === 'labels') return [...(e.added ?? []), ...(e.removed ?? [])].some((l) => l.startsWith('risk:'));
  const m = e.meta ?? {};
  return deciding.some((k) => m[k]) || m['review:state'] === 'APPROVE' || m['review:state'] === 'REQUEST_CHANGES';
}

// the mark of a change; of an edited text, of the words that show
export function sealMark(e: Pick<IssueEvent, 'kind' | 'meta' | 'added' | 'removed' | 'edited' | 'history' | 'seal'>): SealMark | null {
  const last = e.edited ? e.history?.at(-1)?.seal : undefined;
  const edit = !!last && last.state !== 'good' && e.seal?.state === 'good';
  const seal = edit ? last : e.seal;
  if (!seal) return null;
  const what = edit ? 'the last edit is ' : '';
  switch (seal.state) {
    case 'good':
      return seal.agent
        ? { state: 'good', icon: 'key', text: `signed by the agent ${seal.agent}`, why: `Signed with the key of ${seal.by}` }
        : { state: 'good', icon: 'key', text: 'signed', why: `Signed by ${seal.by}, with a key that this project lists` };
    case 'unlisted':
      return { state: 'unlisted', icon: 'key', text: `${what}signed, key not listed`, why: `The signature is good, and ${seal.why}. Settings, Keys` };
    case 'bad':
      return { state: 'bad', icon: 'warn', text: `${what}not signed by its author`, why: `The signature is not valid: ${seal.why}` };
    default:
      return edit || decides(e) ? { state: 'none', text: `${what}not signed`, why: 'Nobody signed this' } : null;
  }
}
