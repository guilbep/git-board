// How a forge says no, or nothing.

// Refused is an answer that says no. Offline is none: the same request may
// work later, or may have worked already.
export class Refused extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}
export class Offline extends Error {}
export class Limited extends Refused {} // too many requests: later, all of them

// Moved: the title is no longer the one that the person replaced
export class Moved extends Refused {
  theirs: string;
  constructor(theirs: string) {
    super(409, `The title changed meanwhile: “${theirs}”.`);
    this.theirs = theirs;
  }
}

// about says that a no is about one thing alone: the rest can go on
export const about = (e: unknown): e is Refused => e instanceof Refused && !(e instanceof Limited) && e.status !== 401;

export const same = (a: string | null | undefined, b: string) => (a ?? '').replaceAll('\r\n', '\n').trim() === b.replaceAll('\r\n', '\n').trim();
