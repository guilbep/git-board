// The phone's side of the notifications (server/notify.ts). The server knows
// this phone's address at its push service and what the login may read; the
// login itself passes through at each opening and is not kept there.
import { ref } from 'vue';
import { one, write } from './db.ts';
import { chooses } from './oauth.ts';
import { fresh, logins, nameOf, repos } from './state.ts';
import type { Login } from './types.ts';

// none: this browser can't. home: an iPhone can, from its home screen alone
export const notices = ref<'none' | 'home' | 'blocked' | 'off' | 'on'>('none');
interface Said { at: number; sum: string }

const able = () => logins.value.filter(chooses);
export const phone = () => navigator.serviceWorker.ready.then((r) => r.pushManager);

export async function look(): Promise<void> {
  if (!__LOGIN__ || !able().length) notices.value = 'none';
  else if (!('PushManager' in window && 'Notification' in window && 'serviceWorker' in navigator)) notices.value = 'standalone' in navigator ? 'home' : 'none';
  else if (Notification.permission === 'denied') notices.value = 'blocked';
  else notices.value = (await one<Said>('kv', 'notices')) && Notification.permission === 'granted' ? 'on' : 'off';
}

async function post(what: string, body: unknown): Promise<Record<string, string>> {
  const r = await fetch(`${location.origin}${location.pathname}notify/${what}`, { method: 'POST', body: JSON.stringify(body), signal: AbortSignal.timeout(20_000) }).catch(() => undefined);
  if (r?.ok) return (await r.json()) as Record<string, string>;
  const e = r && ((await r.json().catch(() => ({}))) as { error?: string }).error;
  throw new Error(e === 'not_set_up' ? 'This page can not send notifications yet: its server is not set up.' : e === 'bad_login' ? 'GitHub does not know this login any more. Log in again.' : 'The server of this page does not answer. Try it again later.');
}

async function tellServer(): Promise<void> {
  const { key } = await post('key', {});
  const p = await phone();
  const make = () => p.subscribe({ userVisibleOnly: true, applicationServerKey: key! });
  const sub = await make().catch(async (e: unknown) => {
    const old = await p.getSubscription(); // made with another key
    if (!old) throw e;
    await old.unsubscribe();
    return make();
  });
  const j = sub.toJSON();
  for (const l of able()) await post('on', { token: await fresh(l), phone: { endpoint: j.endpoint, p256dh: j.keys?.p256dh, auth: j.keys?.auth } });
  await write([{ store: 'kv', key: 'notices', value: { at: Date.now(), sum: sum() } satisfies Said }]);
}
const sum = () => [...able().map((l) => l.login), ...[...repos.value.keys()].sort()].join(' ');

// turnOn is for a press: a phone asks its person only then
export async function turnOn(): Promise<void> {
  if ((await Notification.requestPermission()) === 'granted') await tellServer();
  await look();
}
// again tells the server that this phone is still there, and which
// repositories it reads now: twice a day, or when they changed
export async function again(): Promise<void> {
  await look();
  const had = notices.value === 'on' && (await one<Said>('kv', 'notices'));
  if (!had || (Date.now() - had.at < 43_200_000 && had.sum === sum())) return;
  await tellServer().catch(() => {}); // the next opening tries it again
}
// turnOff ends it here whether the server hears it or not: it finds the phone
// gone at its next message
export async function turnOff(of?: Login): Promise<void> {
  if (!(await one<Said>('kv', 'notices'))) return;
  const sub = await (await phone()).getSubscription();
  if (sub) for (const l of of ? [of] : able()) await post('off', { login: nameOf(l.login), phone: { endpoint: sub.endpoint } }).catch(() => {});
  if (of && able().length > 1) return;
  await sub?.unsubscribe();
  await write([{ store: 'kv', key: 'notices' }]);
  await look();
}
