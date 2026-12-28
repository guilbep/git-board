// The one error shape of v2's API (docs/rewrite/api.md): {code, message,
// field}. Pure, no "@/" imports: node runs error.test.ts on it.

import type { PasskeyAsk } from '../passkey.ts';

// The codes of api.md's table, and the page's own for a server it can't
// reach.
export type ErrorCode =
  | 'invalid' | 'not-json' | 'not-found' | 'experimental' | 'no-identity' | 'changed'
  | 'stale' | 'busy' | 'ask' | 'missing' | 'forbidden' | 'passkey' | 'not-connected' | 'other-user' | 'internal' | 'unreachable';

// ApiError is the one error shape, {code, message, field}, and the status.
// (fields set by hand: node's tests strip types, and refuse parameter
// properties)
export class ApiError extends Error {
  readonly status: number;
  readonly code: ErrorCode | string;
  readonly field: string;
  constructor(message: string, status: number, code: ErrorCode | string, field = '') {
    super(message);
    this.status = status;
    this.code = code;
    this.field = field;
  }
}

// isStale: the write named a version the entity has moved from (412).
export const isStale = (e: unknown): e is ApiError => e instanceof ApiError && e.code === 'stale';
export const isNotFound = (e: unknown): e is ApiError => e instanceof ApiError && e.code === 'not-found';

// The server's errors are the CLI's too, and some end on the command that
// helps. A page never tells a person to type a command (GB-59): each such
// ending becomes the page's own way, or goes.
// the box of Settings › Sync that sets [forges] publish-private
export const publishLabel = "Publish what came from a project that isn't public";
// the box beside Import a scan…, in the Security step
export const allLabel = 'Also take what this issue did not change';
const publishBox = `“${publishLabel}”`;
const pageWords: [RegExp, string][] = [
  [/: git board pull first$/, ': pull first, in Sync'],
  // the reset guard (app/reset.go, ErrStartedOver): not always at the end,
  // a check joins it with the steps after it
  [/: git board reset --hard (\S+) takes it/g, ": Take $1's board, in Settings › Sync › Start over, takes it"],
  [/: git board push --prune makes (\S+) match, git board reset --hard \S+ goes back to it/g,
    ": Give $1 this board, in Settings › Sync › Start over, makes $1 match. Take $1's board goes back to it"],
  // a give on a clone that didn't start over: the page's Empty first
  [/; git board reset --hard first$/, ": Empty this clone's board, in Settings › Sync › Start over, first"],
  [/: run git board project sync to see the conflicts$/, ': sync the project, in Settings › Sync, to see the conflicts'],
  [/choose one \(git board me --new, Settings › You\), or pass --me \/ set GIT_BOARD_ME$/, 'choose one in Settings › You'],
  [/; git board delete \S+ deletes it$/, '; Delete, in its menu, deletes it'],
  [/: post it again with git board comment \S+$/, ': post it again'],
  [/: a deploy, or git-board release cut, pushes it first$/, ': a deploy pushes it first'],
  [/: git board me \S+$/, ''],
  // what a sync sends (app/sendingwords.go): the page's box, and its Check
  [/ wait for --allow-create$/, ' wait until the box that creates issues is ticked, in Settings › Sync'],
  [/^git board project push --check lists its values$/, 'Check, in Settings › Sync, lists its values'],
  // [forges] publish-private (app/forges.go's kept note, app/remote.go's
  // push refusals): the page has a box for it
  [/\. publish-private under \[forges\] in the configuration sends it/g, `. Tick ${publishBox}, in Settings › Sync, to send it`],
  [/: set publish-private under \[forges\] in \.git-board\.toml to push it anyway/g, `: tick ${publishBox}, in Settings › Sync, to push it anyway`],
  // the import of a scan (app/importfindings.go): the page has a box for one
  // choice, and leaves the other to the command
  [/--all takes (it|them)/g, `“${allLabel}” takes $1`],
  [/: say which one was scanned with --commit$/, ': scan the branch as it is now, and import that'],
];
export const forPage = (text: string): string => pageWords.reduce((t, [re, to]) => t.replace(re, to), text);

// message is what to show a person for an error.
export const message = (e: unknown): string => forPage(e instanceof Error ? e.message : String(e));

// errorOf reads the error shape; a body that isn't it (a proxy's page) is
// the message as it is.
export function errorOf(body: string): { code: string; message: string; field: string; passkey?: PasskeyAsk } {
  try {
    const p = JSON.parse(body) as { code?: unknown; message?: unknown; field?: unknown; passkey?: PasskeyAsk };
    if (p && typeof p === 'object' && typeof p.message === 'string') {
      return { code: typeof p.code === 'string' ? p.code : '', message: p.message, field: typeof p.field === 'string' ? p.field : '', ...(p.passkey && { passkey: p.passkey }) };
    }
  } catch {
    // not JSON
  }
  return { code: '', message: body, field: '' };
}

