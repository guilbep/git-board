// One person's phones, and the repositories that GitHub said they may read. It
// has no token and no issue. Cloudflare keeps one object for each person, and
// runs one request of it at a time.
import type { Note } from './news.ts';
import { MOST, carried, makeKeys, send, type Keys, type Phone } from './push.ts';
import { KEYS, say, type Ask, type Env } from './env.ts';

export interface State { storage: { get<T>(key: string): Promise<T | undefined>; put(key: string, value: unknown): Promise<void>; deleteAll(): Promise<void> } }
interface Kept { id: number; at: number; repos: number[]; phones: Phone[] }
export type On = { id: number; repos: number[]; phone: Phone; from: string };
export type Told = { id?: number | undefined; repo: number; note: Note; from: string };

// a phone that is not heard of any more is told nothing: the person may have
// left an organisation since. Opening Pocket renews it
const LASTS = 30 * 86_400_000;

export class Person {
  state: State;
  env: Env;
  ask: Ask;
  constructor(state: State, env: Env, ask: Ask = (u, i) => fetch(u, i)) {
    this.state = state;
    this.env = env;
    this.ask = ask;
  }

  async fetch(q: Request): Promise<Response> {
    const body = await q.json();
    switch (new URL(q.url).pathname) {
      case '/keys': return say(await this.keys());
      case '/on': return say(await this.on(body as On));
      case '/off': return say(await this.off(body as { endpoint: string }));
      case '/tell': return say(await this.tell(body as Told));
    }
    return say({}, 404);
  }

  // the push's own keys, made once: a new pair would silence every phone
  async keys(): Promise<Keys> {
    const had = await this.state.storage.get<Keys>('keys');
    if (had) return had;
    const made = await makeKeys();
    const other = await this.state.storage.get<Keys>('keys'); // made meanwhile
    if (other) return other;
    await this.state.storage.put('keys', made);
    return made;
  }

  async on(w: On): Promise<{ on: boolean }> {
    if (!carried(w.phone.endpoint)) return { on: false };
    const had = await this.state.storage.get<Kept>('kept');
    const mine = had?.id === w.id ? had.phones : []; // a login can pass to another person: their phones do not
    const fresh = !mine.some((p) => p.endpoint === w.phone.endpoint);
    const kept: Kept = { id: w.id, at: Date.now(), repos: w.repos, phones: [...mine.filter((p) => p.endpoint !== w.phone.endpoint), w.phone].slice(-10) };
    await this.state.storage.put('kept', kept);
    if (fresh) await this.push(kept, [w.phone], { title: 'Notifications are on', body: 'You are told what waits for you: a review, an issue, an answer, or checks that fail.', tag: 'on', url: '#/' }, w.from);
    return { on: true };
  }

  async off(w: { endpoint: string }): Promise<{ on: boolean }> {
    const had = await this.state.storage.get<Kept>('kept');
    if (!had) return { on: false };
    const phones = had.phones.filter((p) => p.endpoint !== w.endpoint);
    if (phones.length) await this.state.storage.put('kept', { ...had, phones });
    else await this.state.storage.deleteAll();
    return { on: false };
  }

  async tell(w: Told): Promise<{ told: number }> {
    const had = await this.state.storage.get<Kept>('kept');
    if (!had || (w.id !== undefined && w.id !== had.id) || !had.repos.includes(w.repo)) return { told: 0 };
    if (Date.now() - had.at > LASTS) {
      await this.state.storage.deleteAll();
      return { told: 0 };
    }
    return { told: await this.push(had, had.phones, w.note, w.from) };
  }

  async push(kept: Kept, phones: Phone[], note: Note, from: string): Promise<number> {
    const keys = (await (await this.env.PEOPLE!.get(this.env.PEOPLE!.idFromName(KEYS)).fetch('https://person/keys', { method: 'POST', body: '{}' })).json()) as Keys;
    let message = JSON.stringify(note);
    if (new TextEncoder().encode(message).length > MOST) message = JSON.stringify({ ...note, body: '' });
    const there = await Promise.all(phones.map((p) => send(this.ask, keys, p, message, from).catch(() => true))); // no answer: it is not gone
    const gone = phones.filter((_, i) => !there[i]).map((p) => p.endpoint);
    if (gone.length) {
      // as it is now: another phone may have come while this one was asked
      const now = (await this.state.storage.get<Kept>('kept')) ?? kept;
      await this.state.storage.put('kept', { ...now, phones: now.phones.filter((p) => !gone.includes(p.endpoint)) });
    }
    return phones.length - gone.length;
  }
}
