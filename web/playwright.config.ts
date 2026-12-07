// The e2e tests: a browser on this checkout's git-board, serving
// throwaway boards (e2e/serve.mjs). make web-e2e; the first run needs
// npx playwright install chromium.
import { defineConfig } from '@playwright/test';
import { availableParallelism, tmpdir } from 'node:os';
import { join } from 'node:path';

// Each worker has its own set of boards: serve.mjs starts one set per
// worker, the next 10 ports up, so files run side by side and a spec sees
// only what its own file did. The tests in one file run in turn.
// E2E_WORKERS sets the count: by default half the cores, at most 8.
// This file is read again in each worker, with its TEST_PARALLEL_INDEX:
// there E2E_PORT and E2E_DIR become the worker's own (e2e/board.ts and
// the specs read them).
const workers = Number(process.env.E2E_WORKERS ?? Math.max(1, Math.min(8, Math.floor(availableParallelism() / 2))));
const base = Number((process.env.E2E_BASE_PORT ??= process.env.E2E_PORT ?? '18421'));
const port = base + 10 * Number(process.env.TEST_PARALLEL_INDEX ?? 0);
process.env.E2E_PORT = String(port);
process.env.E2E_DIR = join(tmpdir(), `git-board-e2e-${port}`); // serve.mjs's dirOf

// the specs that run alone, after the others, one at a time
const alone: string[] = [];

export default defineConfig({
  testDir: 'e2e',
  workers,
  use: { baseURL: `http://127.0.0.1:${port}`, browserName: 'chromium' },
  projects: [
    // the longest files first, so they don't start last
    { name: 'long', testMatch: ['storm.spec.ts', 'stormlive.spec.ts'] },
    { name: 'parallel', testIgnore: ['storm.spec.ts', 'stormlive.spec.ts', ...alone] },
    ...(alone.length ? [{ name: 'alone', testMatch: alone, dependencies: ['long', 'parallel'], workers: 1 }] : []),
  ],
  webServer: {
    command: 'node e2e/serve.mjs',
    url: `http://127.0.0.1:${base + 9}`, // every set answers
    timeout: 300_000, // the web build and the go build come first
    reuseExistingServer: false,
    env: { E2E_PORT: String(base), E2E_WORKERS: String(workers), E2E_TOML: process.env.E2E_TOML ?? '' },
  },
});
