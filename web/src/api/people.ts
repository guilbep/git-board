// Labels, fields, people (docs/rewrite/api.md, routes 15 to 19).
import { get, send } from './http.ts';
import type { AvatarsMode, Everyone, FieldConfig, Items, LabelCount, MeResponse, Person } from './types.ts';

// the labels in use among the issues filter matches (every issue when
// absent), each counted open and closed: the filter panel's counts
export async function getLabels(filter?: string, signal?: AbortSignal, background?: boolean): Promise<LabelCount[]> {
  return (await get<Items<LabelCount>>('/api/labels', { query: { filter }, signal, background })).items;
}

export function getFields(): Promise<Record<string, FieldConfig>> {
  return get('/api/fields');
}

export async function getPeople(): Promise<Person[]> {
  return (await get<Items<Person>>('/api/people')).items;
}

// logout ends the login on the server, then leaves this page: nothing of the
// board stays in it
export async function logout(): Promise<void> {
  await send('POST', '/login/out');
  location.assign('/login/out');
}

export function getMe(): Promise<MeResponse> {
  return get('/api/me');
}

// writes as an existing person, as a new one, or sets board.avatars
// (global: at git's global level, so every repository of yours reads it)
export function setMe(
  to: { id: string } | { name: string; email: string } | { avatars: AvatarsMode; global?: boolean },
): Promise<MeResponse> {
  return send('PUT', '/api/me', { body: to });
}

// Settings › People (routes 70 to 73): every person with its own accounts;
// each write answers the list again
export function getEveryone(): Promise<Everyone> {
  return get('/api/people/all');
}

// the account login has on server, asked of the forge once
export function addAccount(id: string, server: string, login: string): Promise<Everyone> {
  return send('POST', `/api/people/${encodeURIComponent(id)}/accounts`, { body: { server, login } });
}

export function removeAccount(id: string, server: string, account: string): Promise<Everyone> {
  return send('DELETE', `/api/people/${encodeURIComponent(id)}/accounts/${encodeURIComponent(server)}/${encodeURIComponent(account)}`);
}

// id and other are one human, shown under name
export function samePerson(id: string, other: string, name: string): Promise<Everyone> {
  return send('POST', `/api/people/${encodeURIComponent(id)}/same`, { body: { other, name } });
}
