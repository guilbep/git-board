// The e2e tests: a browser on this checkout's git-board, serving
// throwaway boards (e2e/serve.mjs). make web-e2e; the first run needs
// npx playwright install chromium.
import { defineConfig } from '@playwright/test';
import { availableParallelism, tmpdir } from 'node:os';
import { join } from 'node:path';

// Each worker has its own set of boards: serve.mjs starts one set per
// worker, the next 20 ports up, so files run side by side and a spec sees
// only what its own file did. The tests in one file run in turn.
// E2E_WORKERS sets the count: by default the cores, at most 8 (12 was no
// faster on a 14-core laptop; GitHub's runner has 4).
// This file is read again in each worker, with its TEST_PARALLEL_INDEX:
// there E2E_PORT and E2E_DIR become the worker's own (e2e/board.ts and
// the specs read them).
const workers = Number(process.env.E2E_WORKERS ?? Math.min(8, availableParallelism()));
const base = Number((process.env.E2E_BASE_PORT ??= process.env.E2E_PORT ?? '18421'));
const port = base + 20 * Number(process.env.TEST_PARALLEL_INDEX ?? 0);
process.env.E2E_PORT = String(port);
process.env.E2E_DIR = join(tmpdir(), `git-board-e2e-${port}`); // serve.mjs's dirOf
// one more set that no other spec writes to, for budget.spec.ts: it counts
// the requests of a board as it is made (views.spec.ts leaves a view that
// / then opens, three requests more)
process.env.E2E_CLEAN_PORT = String(base + 20 * workers);

// the specs that run alone, after the others, one at a time: they count
// the requests a page asks. budget.spec.ts asked GET /api/config twice on
// /#/settings under a parallel load (a change event landing mid-load),
// interactions.spec.ts missed its card in 5 s on a busy CI runner. To run
// one of them by itself: npx playwright test budget.spec.ts --no-deps
const alone = ['budget.spec.ts', 'interactions.spec.ts'];

// The short set (make web-e2e) leaves out the files that take over 5 s
// of test time. make web-e2e-full (E2E_FULL=1) runs every file: CI on
// each push to main. A file named on the command line of
// the short set that is in this list finds no test: add E2E_FULL=1.
const slow = ['storm.spec.ts', 'stormlive.spec.ts', 'tabs.spec.ts', 'cycle.spec.ts', 'cyclefinish.spec.ts', 'cyclediff.spec.ts', 'verifyrun.spec.ts', 'headerwidth.spec.ts', 'releases.spec.ts', 'requests.spec.ts', 'sendask.spec.ts', ...alone];
const full = !!process.env.E2E_FULL;

export default defineConfig({
  testDir: 'e2e',
  workers,
  // the run's budget, builds and boards included: it fails past 120 s
  // (it took 45 to 80 s on a busy 14-core laptop, 175 s on one worker
  // before), 300 s on CI, whose first go build is cold. A suite that grows
  // past it is split or made faster, not given more time.
  globalTimeout: (process.env.CI ? 300 : 120) * 1000,
  use: { baseURL: `http://127.0.0.1:${port}`, browserName: 'chromium' },
  projects: full
    ? [
        // the longest files first, so they don't start last
        { name: 'long', testMatch: ['storm.spec.ts', 'stormlive.spec.ts'] },
        { name: 'parallel', testIgnore: ['storm.spec.ts', 'stormlive.spec.ts', ...alone] },
        { name: 'alone', testMatch: alone, dependencies: ['long', 'parallel'], workers: 1 },
      ]
    : [{ name: 'short', testIgnore: slow }],
  webServer: {
    command: 'node e2e/serve.mjs',
    url: `http://127.0.0.1:${base + 9}`, // every set answers
    timeout: 300_000, // the web build and the go build come first
    reuseExistingServer: false,
    env: { E2E_PORT: String(base), E2E_WORKERS: String(workers + 1), E2E_TOML: process.env.E2E_TOML ?? '' },
  },
});
