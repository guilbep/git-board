// the copies: other places that hold the whole project, and stand in for
// origin when it does not answer (docs/guide/forges.md, Copies)
import { get, send } from './http.ts';
import type { DeviceLogin } from './sync.ts';

export interface CopyPlace {
  address: string;
  team: boolean; // the project's file names it, else this clone alone
  waits?: boolean; // in the file here, not on the base branch yet
  soon?: boolean; // this clone uses it, the team once the file is on the base branch
  pull?: string; // the pull request that offers it to the team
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
export const shareCopy = (address: string): Promise<CopiesStatus> => send('POST', '/api/copies/share', { body: { address } });
export const useCopy = (address: string): Promise<CopiesStatus> => send('POST', '/api/copies/use', { body: { address } });

// a copy made on a forge in one step: where it can be, and who you are there
export interface CopyHost {
  host: string;
  kind: string;
  login?: string;
  problem?: string;
  device?: boolean; // it can log in in the browser
}
export interface CopyChoices {
  name: string;
  open: boolean; // anyone reads the project: its copy may be public too
  hosts: CopyHost[];
}
export const getCopyChoices = (): Promise<CopyChoices> => get('/api/copies/choices');
export const makeCopy = (c: { host: string; kind: string; name: string; public: boolean; team: boolean }): Promise<CopiesStatus> => send('POST', '/api/copies/make', { body: c });
export const copyLogin = (host: string, kind: string, token: string): Promise<CopyHost> => send('POST', '/api/copies/login', { body: { host, kind, token } });
export const copyLoginDevice = (host: string, kind: string): Promise<DeviceLogin> => send('POST', '/api/copies/login/device', { body: { host, kind } });
