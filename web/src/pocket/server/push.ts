// Web Push: a message that the phone alone can read (RFC 8291, RFC 8188), and
// that says who sends it (VAPID, RFC 8292). Apple's or Google's server carries
// it and sees neither its text nor its title.
type Bytes = Uint8Array<ArrayBuffer>;
export interface Phone { endpoint: string; p256dh: string; auth: string }
export interface Keys { open: string; secret: JsonWebKey } // open: the public key, as a page takes it

export const text = (b: ArrayBuffer | Bytes) => btoa(String.fromCharCode(...new Uint8Array(b))).replaceAll('+', '-').replaceAll('/', '_').replaceAll('=', '');
export const bytes = (s: string): Bytes => Uint8Array.from(atob(s.replaceAll('-', '+').replaceAll('_', '/')), (c) => c.charCodeAt(0));
const utf8 = (s: string): Bytes => new TextEncoder().encode(s);
const join = (...a: Bytes[]): Bytes => {
  const out = new Uint8Array(a.reduce((n, x) => n + x.length, 0));
  let at = 0;
  for (const x of a) {
    out.set(x, at);
    at += x.length;
  }
  return out;
};
const derive = async (secret: Bytes, salt: Bytes, info: Bytes, length: number): Promise<Bytes> =>
  new Uint8Array(await crypto.subtle.deriveBits({ name: 'HKDF', hash: 'SHA-256', salt, info }, await crypto.subtle.importKey('raw', secret, 'HKDF', false, ['deriveBits']), length * 8));

// a push service takes 4096 bytes, and Apple less than that with the header
export const MOST = 3000;
export async function seal(phone: Phone, message: string, given?: { pair: CryptoKeyPair; salt: Bytes }): Promise<Bytes> {
  const pair = given?.pair ?? ((await crypto.subtle.generateKey({ name: 'ECDH', namedCurve: 'P-256' }, true, ['deriveBits'])) as CryptoKeyPair);
  const salt = given?.salt ?? crypto.getRandomValues(new Uint8Array(16));
  const theirs = bytes(phone.p256dh);
  const ours = new Uint8Array(await crypto.subtle.exportKey('raw', pair.publicKey));
  const shared = new Uint8Array(await crypto.subtle.deriveBits({ name: 'ECDH', public: await crypto.subtle.importKey('raw', theirs, { name: 'ECDH', namedCurve: 'P-256' }, false, []) }, pair.privateKey, 256));
  const secret = await derive(shared, bytes(phone.auth), join(utf8('WebPush: info\0'), theirs, ours), 32);
  const key = await crypto.subtle.importKey('raw', await derive(secret, salt, utf8('Content-Encoding: aes128gcm\0'), 16), 'AES-GCM', false, ['encrypt']);
  const iv = await derive(secret, salt, utf8('Content-Encoding: nonce\0'), 12);
  const sealed = new Uint8Array(await crypto.subtle.encrypt({ name: 'AES-GCM', iv }, key, join(utf8(message), new Uint8Array([2]))));
  return join(salt, new Uint8Array([0, 0, 16, 0, ours.length]), ours, sealed);
}

const ECDSA = { name: 'ECDSA', namedCurve: 'P-256' };
export async function makeKeys(): Promise<Keys> {
  const pair = (await crypto.subtle.generateKey(ECDSA, true, ['sign', 'verify'])) as CryptoKeyPair;
  return { open: text((await crypto.subtle.exportKey('raw', pair.publicKey)) as ArrayBuffer), secret: (await crypto.subtle.exportKey('jwk', pair.privateKey)) as JsonWebKey };
}
async function signed(keys: Keys, endpoint: string, from: string): Promise<string> {
  const part = (v: unknown) => text(utf8(JSON.stringify(v)));
  const claim = `${part({ typ: 'JWT', alg: 'ES256' })}.${part({ aud: new URL(endpoint).origin, exp: Math.floor(Date.now() / 1000) + 3600, sub: from })}`;
  const key = await crypto.subtle.importKey('jwk', keys.secret, ECDSA, false, ['sign']);
  return `vapid t=${claim}.${text(await crypto.subtle.sign({ name: 'ECDSA', hash: 'SHA-256' }, key, utf8(claim)))}, k=${keys.open}`;
}

// the servers of the browsers' makers: the address comes from a page, and this
// server must not be sent anywhere else
const carriers = [/(^|\.)push\.apple\.com$/, /^fcm\.googleapis\.com$/, /^updates\.push\.services\.mozilla\.com$/, /\.notify\.windows\.com$/];
export function carried(endpoint: string): boolean {
  if (!URL.canParse(endpoint)) return false;
  const u = new URL(endpoint);
  return u.protocol === 'https:' && !u.port && !u.username && carriers.some((c) => c.test(u.hostname));
}

// send gives the message to the phone's push service. False: this phone is
// gone, and takes no more
export async function send(ask: (url: string, init: RequestInit) => Promise<Response>, keys: Keys, phone: Phone, message: string, from: string): Promise<boolean> {
  const r = await ask(phone.endpoint, {
    method: 'POST', redirect: 'manual',
    headers: { Authorization: await signed(keys, phone.endpoint, from), 'Content-Encoding': 'aes128gcm', 'Content-Type': 'application/octet-stream', TTL: '86400', Urgency: 'high' },
    body: await seal(phone, message),
  });
  return r.status !== 404 && r.status !== 410;
}
