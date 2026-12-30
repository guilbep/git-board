// The checks' run from the cycle panel (POST /api/issues/{id}/tests/run,
// on loopback alone): the base's checks the head lacks a proof of, and
// what a "checks" live event means for the issue shown.

export interface ProofCheck {
  name: string;
  proven: boolean;
  verdict?: string; // PASSED or FAILED, none when not run
  signer?: string;
  result?: { log?: string }; // the run: log names what it printed
}

// a bug's checks at the commit that added its test (app.RedRun)
export interface RedRun {
  commit: string;
  checks: ProofCheck[];
}
export const redRun = (c: object): RedRun | null => (c as { red?: RedRun }).red ?? null;

// the cycle's proof: the gate at the head, at steps 5 and 6 when the
// base declares checks, and at the merged commit at Verify
// (app.CycleView's Proof)
export const proofChecks = (c: object): ProofCheck[] =>
  (c as { proof?: { checks: ProofCheck[] } }).proof?.checks ?? [];

// the commit the proof was read at (app.CycleView's ProofAt)
export const proofAt = (c: object): string =>
  (c as { proof_at?: string }).proof_at ?? "";

// the cycle's suites ([cycle.tests.*]) at the head: they never gate
// (a where = "ci" one is listed, never run here)
export const suiteChecks = (c: object): (ProofCheck & { ci?: boolean })[] =>
  (c as { suites?: (ProofCheck & { ci?: boolean })[] }).suites ?? [];

export const unproven = (c: object): string[] =>
  proofChecks(c)
    .filter((k) => !k.proven)
    .map((k) => k.name);

// checksEvent says what a live event tells the issue id: a check ended
// (step), the run ended (done), or nothing of its run (null)
export function checksEvent(
  e: {
    kind: string;
    id?: string | undefined;
    step?: { state?: string | undefined } | undefined;
  },
  id: string,
): "step" | "done" | null {
  if (e.kind !== "checks" || e.id !== id) return null;
  return e.step?.state === "done" ? "done" : "step";
}
