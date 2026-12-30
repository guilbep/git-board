// the copies: other places that hold the whole project, and stand in for
// origin when it does not answer (docs/guide/forges.md, Copies)
import { get, send } from './http.ts';

export interface CopyPlace {
  address: string;
  team: boolean; // the project's file names it, else this clone alone
  waits?: boolean; // in the file here, not on the base branch yet
  sent_at?: string; // when a sync last left it up to date
  problem?: string; // of the last sync with it
}
export interface CopiesStatus {
  copies: CopyPlace[];
  note?: string;
}
export const getCopies = (): Promise<CopiesStatus> => get('/api/copies', { background: true });
export const addCopy = (address: string, team: boolean): Promise<CopiesStatus> => send('POST', '/api/copies', { body: { address, team } });
export const removeCopy = (address: string): Promise<CopiesStatus> => send('DELETE', '/api/copies', { query: { address } });
export const useCopy = (address: string): Promise<CopiesStatus> => send('POST', '/api/copies/use', { body: { address } });
