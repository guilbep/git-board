// Settings › Keys: who can sign a change, and what this computer signs.
// Each write answers the keys after it.
import { get, send } from './http.ts';

export interface SignKey {
  name: string;
  agent?: string; // coder of coder@alice, and of alice
  of?: string;
  type: string;
  key: string; // in base64
  fingerprint: string;
  for: ('changes' | 'checks' | 'releases')[];
  before?: string; // it counts until this day
  yours?: boolean;
  host?: string; // a passkey's: the web address that it belongs to
  on_base: boolean;
}

export interface Keys {
  base: string;
  file: string;
  required: boolean; // on the base: only signed decisions count
  required_here: boolean; // in .git-board.toml here
  not_on_base: boolean;
  base_error?: string;
  keys: SignKey[];
  name?: string; // what your key is listed as; none while you chose nobody
  signs: '' | 'all' | 'decisions' | 'none';
  yours?: SignKey;
  key_error?: string;
  silent?: string; // why the key did not sign the last change
  hosted?: boolean; // the server is not this person's computer
}

export const getKeys = (): Promise<Keys> => get<Keys>('/api/keys');
// key: a .pub file's line, '' for this computer's own; name: a login, '' for you
export const addKey = (name: string, key: string): Promise<Keys> => send<Keys>('POST', '/api/keys', { body: { name, key } });
export const patchKeys = (body: { key?: string; until?: string; signs?: string; required?: boolean }): Promise<Keys> => send<Keys>('PATCH', '/api/keys', { body });
export const removeKey = (key: string): Promise<Keys> => send<Keys>('DELETE', '/api/keys', { query: { key } });
