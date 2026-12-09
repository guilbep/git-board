// Verify after a merge, on the verify board (serve.mjs, E2E_PORT + 10):
// its base declares a check, the fake GitHub merges as a merge commit of
// its own, and Run the checks now runs there, signs the result, and frees
// the sign-off with no reason.
import { expect, test, type APIRequestContext } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { join } from 'node:path';
import { errors, identity, issue } from './board';

test.use({ baseURL: `http://127.0.0.1:${Number(process.env.E2E_PORT ?? '18421') + 10}` });

const env = { ...process.env, GIT_AUTHOR_NAME: 'E2E', GIT_AUTHOR_EMAIL: 'e2e@example.com', GIT_COMMITTER_NAME: 'E2E', GIT_COMMITTER_EMAIL: 'e2e@example.com' };
const git = (args: string[], input?: string) => execFileSync('git', args, { cwd: join(process.env.E2E_DIR ?? '', 'verify'), env, input }).toString().trim();

// a commit on parent adding a file, made with plumbing alone
function commitOn(parent: string, path: string, text: string) {
  const blob = git(['hash-object', '-w', '--stdin'], text);
  const tree = git(['mktree'], `${git(['ls-tree', parent])}\n100644 blob ${blob}\t${path}\n`);
  return git(['commit-tree', tree, '-p', parent, '-m', `add ${path}`]);
}

// one cycle action, from the version read now
async function act(request: APIRequestContext, id: string, action: string, data: object = {}) {
  const { version } = (await (await request.get(`/api/issues/${id}/cycle`)).json()) as { version: string };
  const r = await request.post(`/api/issues/${id}/cycle/${action}`, { data, headers: { 'If-Match': `"${version}"` } });
  expect(r.ok(), await r.text()).toBeTruthy();
}

test('Run the checks now runs at the merged commit and frees the sign-off', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E verify run', ['status=in-review']);
  expect((await request.patch(`/api/issues/${made.id}`, { data: { body: '- [ ] it saves\n' } })).ok()).toBeTruthy();
  // the branch, then the base moves on: the merge's files differ from the branch's
  const branch = `feat/${made.id.slice(0, 7)}-run`;
  const head = commitOn('refs/remotes/origin/main', `${made.id.slice(0, 7)}.go`, 'package x\n');
  git(['update-ref', `refs/heads/${branch}`, head]);
  git(['update-ref', `refs/remotes/origin/${branch}`, head]);
  git(['update-ref', 'refs/remotes/origin/main', commitOn('refs/remotes/origin/main', `${made.id.slice(0, 7)}-base.txt`, 'moved\n')]);
  await act(request, made.id, 'open-pull', { branch });
  await act(request, made.id, 'merge', { number: 1, sha: head });
  const merged = git(['rev-parse', 'refs/remotes/origin/main']);
  expect(git(['rev-list', '--parents', '-n', '1', merged]).split(' ')).toContain(head);
  expect((await request.patch(`/api/issues/${made.id}`, { data: { set: ['status=qa'] } })).ok()).toBeTruthy();

  await page.goto(`/#/issues/${made.id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await expect(panel.getByText(/Step 7/)).toBeVisible();
  const answer = panel.getByTestId('verify-answer');
  await expect(answer).toHaveText('Not yet. Left to do: run the checks, then look at 1 criterion.');
  await expect(panel.getByTestId('verify-unproven')).toContainText(`No signed result at the merged commit ${merged.slice(0, 7)}`);
  await panel.getByRole('checkbox', { name: 'it saves' }).check();
  await expect(answer).toHaveText('Not yet. Left to do: run the checks.');
  await panel.getByRole('button', { name: 'Run the checks now' }).click();
  await expect(answer).toHaveText('Yes. You can sign off.', { timeout: 30_000 });
  await expect(panel.getByRole('group', { name: 'The checks' })).toContainText('ok: PASSED, signed by e2e');
  // the signed result is the merged commit's, not the branch's
  const cyc = (await (await request.get(`/api/issues/${made.id}/cycle`)).json()) as { proof_at: string; proof: { proven: boolean; checks: { result?: { commit: string } }[] } };
  expect(cyc.proof_at).toBe(merged);
  expect(cyc.proof.proven).toBe(true);
  expect(cyc.proof.checks[0]?.result?.commit).toBe(merged);
  // free: no reason asked
  await expect(panel.getByRole('button', { name: 'Sign off anyway, and say why' })).toHaveCount(0);
  await panel.getByRole('button', { name: 'Sign off qa' }).click();
  await expect(page.locator('.gb-ptop-state', { hasText: 'Closed' })).toBeVisible();
  expect(errs).toEqual([]);
});
