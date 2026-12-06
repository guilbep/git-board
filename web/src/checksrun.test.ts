import { test } from "node:test";
import assert from "node:assert/strict";
import { checksEvent, proofChecks, unproven } from "./checksrun.ts";

test("unproven names the checks the head lacks a proof of", () => {
  assert.deepEqual(unproven({}), []);
  const c = {
    proof: {
      checks: [
        { name: "vet", proven: true, verdict: "PASSED" },
        { name: "lint", proven: false, verdict: "FAILED" },
        { name: "types", proven: false },
      ],
    },
  };
  assert.deepEqual(unproven(c), ["lint", "types"]);
  assert.equal(proofChecks(c).length, 3);
});

test("a checks event of this issue is a step, then done; others are nothing", () => {
  assert.equal(
    checksEvent({ kind: "checks", id: "a1", step: { state: "PASSED" } }, "a1"),
    "step",
  );
  assert.equal(
    checksEvent({ kind: "checks", id: "a1", step: { state: "done" } }, "a1"),
    "done",
  );
  assert.equal(
    checksEvent({ kind: "checks", id: "b2", step: { state: "done" } }, "a1"),
    null,
  );
  assert.equal(checksEvent({ kind: "issue", id: "a1" }, "a1"), null);
});
