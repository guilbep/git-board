// Passkeys: a person without an SSH key signs a decision with the finger, the
// face or the PIN of their own computer or phone. The key never leaves it.
// No "@/" imports: node runs passkey.test.ts on it.

export interface PasskeyAsk {
  id: string;
  challenge: string; // base64: what the passkey signs
  what: string;
}

const b64 = (b: ArrayBuffer | Uint8Array) => btoa(String.fromCharCode(...new Uint8Array(b)));
const bytes = (s: string) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));

// A passkey belongs to a host name, never to an address of numbers, and a
// browser gives one to a page on https or localhost alone.
export const hasPasskeys = (): boolean =>
  typeof PublicKeyCredential !== 'undefined' && isSecureContext && !/^[\d.]+$|:|^\[/.test(location.hostname);

// what every write says of this page: that it can ask its person
export const passkeyHeaders = (): Record<string, string> => (hasPasskeys() ? { 'X-Git-Board-Passkey': location.hostname } : {});

// signPasskey asks the person to sign, and gives the header that the same
// write takes then. It throws when they do not.
export async function signPasskey(ask: PasskeyAsk): Promise<Record<string, string>> {
  const c = (await navigator.credentials.get({ publicKey: { challenge: bytes(ask.challenge), rpId: location.hostname, userVerification: 'required' } })) as PublicKeyCredential | null;
  if (!c) throw new Error('no passkey');
  const r = c.response as AuthenticatorAssertionResponse;
  const answer = { id: ask.id, auth: b64(r.authenticatorData), client: b64(r.clientDataJSON), sig: b64(r.signature) };
  return { 'X-Git-Board-Signature': btoa(JSON.stringify(answer)) };
}

// makePasskey makes one on this device, and gives its public key as a line of
// a .pub file.
export async function makePasskey(name: string): Promise<string> {
  const c = (await navigator.credentials.create({
    publicKey: {
      challenge: crypto.getRandomValues(new Uint8Array(32)),
      rp: { id: location.hostname, name: 'git-board' },
      user: { id: new TextEncoder().encode(name).slice(0, 64), name, displayName: name },
      pubKeyCredParams: [{ type: 'public-key', alg: -7 }], // ECDSA on P-256, what SSH reads
      authenticatorSelection: { residentKey: 'required', userVerification: 'required' },
    },
  })) as PublicKeyCredential | null;
  const spki = (c?.response as AuthenticatorAttestationResponse | undefined)?.getPublicKey();
  if (!spki) throw new Error('no passkey');
  return publicLine(new Uint8Array(spki), location.hostname);
}

// publicLine is a P-256 public key (SPKI) as OpenSSH writes the one of a
// security key that belongs to a host.
export function publicLine(spki: Uint8Array, host: string): string {
  const kind = 'sk-ecdsa-sha2-nistp256@openssh.com';
  const text = new TextEncoder();
  const parts = [text.encode(kind), text.encode('nistp256'), spki.slice(-65), text.encode(host)];
  const out: number[] = [];
  for (const p of parts) out.push(p.length >>> 24, (p.length >>> 16) & 255, (p.length >>> 8) & 255, p.length & 255, ...p);
  return `${kind} ${b64(new Uint8Array(out))}`;
}

// keyLine reads what someone sent to be listed: a .pub file's line, or the
// line of a signers file, that has the login before the key.
export function keyLine(text: string): { login: string; key: string } {
  const words = text.trim().split(/\s+/);
  const i = words.findIndex((w) => /^(ssh|ecdsa|sk-ssh|sk-ecdsa)-/.test(w));
  if (i < 0) return { login: '', key: text.trim() };
  return { login: i > 0 ? words[0]! : '', key: words.slice(i, i + 2).join(' ') };
}
