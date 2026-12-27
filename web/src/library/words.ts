import type { HomeCheckout, HomeNews, HomeStep } from '../api/home.ts';
import { ago } from '../work.ts';

export const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
export const sentence = (s: string) => (s.charAt(0).toUpperCase() + s.slice(1)).replace(/^Sign off qa$/, 'Sign off QA');
export const stepOf = (s?: HomeStep) => (s ? `${s.name}, step ${s.number} of ${s.of}` : '');
export const newsOf = (n: HomeNews) => sentence(n.what) + (n.who.length ? `, by ${n.who.join(', ')}` : '');
export const stateOf = (t: HomeCheckout) => [t.title, stepOf(t.step) || (t.commit && t.commit.subject), t.commit && ago(t.commit.at)].filter(Boolean).join(', ');
