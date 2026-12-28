import assert from 'node:assert/strict';
import { test } from 'node:test';
import { keyLine, publicLine } from './passkey.ts';

test('a passkey’s public key is a line that OpenSSH reads', () => {
  const spki = new Uint8Array(91).fill(7);
  spki[26] = 4;
  const [kind, key] = publicLine(spki, 'localhost').split(' ');
  assert.equal(kind, 'sk-ecdsa-sha2-nistp256@openssh.com');
  const raw = Buffer.from(key!, 'base64');
  assert.equal(raw.readUInt32BE(0), 34);
  assert.equal(raw.length, 4 + 34 + 4 + 8 + 4 + 65 + 4 + 9);
  assert.equal(raw.subarray(-9).toString(), 'localhost');
});

test('a line that someone sent fills the login and the key', () => {
  assert.deepEqual(keyLine('claire namespaces="git-board-change" sk-ecdsa-sha2-nistp256@openssh.com AAAA'), { login: 'claire', key: 'sk-ecdsa-sha2-nistp256@openssh.com AAAA' });
  assert.deepEqual(keyLine(' ssh-ed25519 AAAA bob@laptop\n'), { login: '', key: 'ssh-ed25519 AAAA' });
  assert.deepEqual(keyLine('nothing'), { login: '', key: 'nothing' });
});
