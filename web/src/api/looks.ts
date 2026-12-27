// The look that this computer keeps for its pages (docs/rewrite/api.md).
import type { Looks } from '@/design/looks';
import { get, send } from './http.ts';

export const getLooks = () => get<Looks>('/api/looks', { background: true });
export const keepLook = (look: string) => send<Looks>('PUT', '/api/looks', { body: { look }, background: true });
