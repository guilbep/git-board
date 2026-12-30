// whole asks a forge, and reads all of its answer: null when none came, or half
// of one. On a phone a connection can also stay open and say nothing.
export async function whole(url: string, init: RequestInit): Promise<Response | null> {
  try {
    const r = await fetch(url, { ...init, signal: AbortSignal.timeout(60_000) });
    return new Response((await r.text()) || null, { status: r.status, headers: r.headers });
  } catch {
    return null;
  }
}
