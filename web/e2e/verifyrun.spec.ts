// Verify after a merge, on the verify board (serve.mjs, E2E_PORT + 10):
// its base declares a check, the fake GitHub merges as a merge commit of
// its own, and Run the checks now runs there, signs the result, and frees
// the sign-off with no reason.
import { expect, test, type APIRequestContext } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { tmpdir } from 'node:os';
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

// an issue at Verify, its branch merged as a merge commit: that commit
async function mergedAtVerify(request: APIRequestContext, title: string, body: string) {
  await identity(request);
  const made = await issue(request, title, ['status=in-review']);
  expect((await request.patch(`/api/issues/${made.id}`, { data: { body } })).ok()).toBeTruthy();
  // the branch, then the base moves on: the merge's files differ from the branch's
  const branch = `feat/${made.id.slice(0, 7)}-run`;
  const head = commitOn('refs/remotes/origin/main', `${made.id.slice(0, 7)}.go`, 'package x\n');
  git(['update-ref', `refs/heads/${branch}`, head]);
  git(['update-ref', `refs/remotes/origin/${branch}`, head]);
  git(['update-ref', 'refs/remotes/origin/main', commitOn('refs/remotes/origin/main', `${made.id.slice(0, 7)}-base.txt`, 'moved\n')]);
  await act(request, made.id, 'open-pull', { branch });
  const { evidence } = (await (await request.get(`/api/issues/${made.id}/cycle`)).json()) as { evidence: { pr: { number: number } } };
  await act(request, made.id, 'merge', { number: evidence.pr.number, sha: head });
  const merged = git(['rev-parse', 'refs/remotes/origin/main']);
  expect(git(['rev-list', '--parents', '-n', '1', merged]).split(' ')).toContain(head);
  expect((await request.patch(`/api/issues/${made.id}`, { data: { set: ['status=qa'] } })).ok()).toBeTruthy();
  return { id: made.id, merged };
}

test('Run the checks now runs at the merged commit and frees the sign-off', async ({ page, request }) => {
  const errs = errors(page);
  const made = await mergedAtVerify(request, 'E2E verify run', '- [ ] it saves\n');
  const { merged } = made;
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

test('criteria proved by a test: their own group, nothing to do; the rest for a person, with how and why', async ({ page, request }) => {
  const errs = errors(page);
  const { id } = await mergedAtVerify(request, 'E2E verify proved', '- [ ] it saves (proved by: e2e)\n- [ ] it syncs (how: open Settings, Sync) (proved by: nope)\n- [ ] it reads\n');
  await page.setViewportSize({ width: 360, height: 800 });
  await page.goto(`/#/issues/${id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  const answer = panel.getByTestId('verify-answer');
  await expect(answer).toHaveText('Not yet. Left to do: run the checks, then look at 3 criteria.');
  const mine = panel.getByRole('group', { name: 'For you to look at' });
  await expect(mine).toContainText('e2e: not run');
  // the suite run from its criterion, at the merged commit
  await mine.getByRole('button', { name: 'Run e2e' }).click();
  await expect(answer).toHaveText('Not yet. Left to do: run the checks, then look at 2 criteria.', { timeout: 30_000 });
  const proved = panel.getByRole('group', { name: 'Proved by a test' });
  await expect(proved).toContainText('Proved by a test · 1 of 2 · nothing to do');
  await expect(proved).toContainText('it saves');
  await expect(proved).toContainText('e2e · PASSED');
  await expect(proved.getByRole('checkbox')).toHaveCount(0);
  await expect(mine).toContainText('For you to look at · 0 of 2');
  await expect(mine.getByRole('checkbox')).toHaveCount(2);
  await expect(mine).toContainText('How to test: open Settings, Sync');
  await expect(mine).toContainText('nope: not declared');
  await expect(mine.getByRole('button', { name: 'Run nope' })).toHaveCount(0);
  await expect(panel).not.toContainText('(proved by');
  await expect(panel).not.toContainText('(how:');
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  expect(errs).toEqual([]);
});

test('at Code, Mark the plan delivered commits its status on the issue’s branch, not on the base', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E deliver the plan', ['status=in-progress']);
  const short = made.id.slice(0, 7);
  const branch = `feat/${short}-plan`;
  const path = `docs/src/implementation-plans/${short}.md`;
  // the branch: a test and the plan, made with plumbing on its own index
  const index = { ...env, GIT_INDEX_FILE: join(tmpdir(), `e2e-index-plan-${short}`) };
  const idx = (args: string[], input?: string) => execFileSync('git', args, { cwd: join(process.env.E2E_DIR ?? '', 'verify'), env: index, input }).toString().trim();
  idx(['read-tree', 'refs/remotes/origin/main']);
  idx(['update-index', '--add', '--cacheinfo', `100644,${git(['hash-object', '-w', '--stdin'], 'package x\n')},x_test.go`]);
  idx(['update-index', '--add', '--cacheinfo', `100644,${git(['hash-object', '-w', '--stdin'], `---\nissue: ${short}\nstatus: accepted\n---\n\nThe plan.\n`)},${path}`]);
  const head = git(['commit-tree', idx(['write-tree']), '-p', 'refs/remotes/origin/main', '-m', 'a plan and a test']);
  git(['update-ref', `refs/heads/${branch}`, head]);
  git(['update-ref', `refs/remotes/origin/${branch}`, head]);
  const base = git(['rev-parse', 'refs/remotes/origin/main']);
  const main = git(['rev-parse', 'refs/heads/main']);

  await page.goto(`/#/issues/${made.id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await expect(panel.getByText(/Step 5 · Code/)).toBeVisible();
  const deliver = panel.getByRole('group', { name: 'Mark the plan delivered' });
  await expect(deliver.getByTestId('cycle-plan-deliver')).toHaveText(`The plan is not marked delivered. Mark the plan delivered writes status: delivered in ${path} on ${branch}, as one commit on this machine. Push the branch then sends it with the pull request, and the checks at the new head wait for a run.`);
  await deliver.getByRole('button', { name: 'Mark the plan delivered' }).click();
  await expect(panel.getByTestId('cycle-ahead')).toHaveText('1 commit here is not on origin yet.');
  await expect(deliver).toHaveCount(0);
  expect(git(['show', `${branch}:${path}`])).toContain('status: delivered');
  expect(git(['rev-parse', `${branch}^`])).toBe(head);
  expect(git(['rev-parse', 'refs/remotes/origin/main'])).toBe(base);
  expect(git(['rev-parse', 'refs/heads/main'])).toBe(main);
  expect(errs).toEqual([]);
});

test('Send back to in-progress from Verify, with what is missing kept on the issue', async ({ page, request }) => {
  const errs = errors(page);
  const { id } = await mergedAtVerify(request, 'E2E send back', '- [ ] it saves\n');
  await page.goto(`/#/issues/${id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await panel.getByRole('button', { name: 'Send back to in-progress' }).click();
  const form = panel.getByRole('form', { name: 'Send the issue back' });
  await expect(form.getByRole('button', { name: 'Send back' })).toBeDisabled();
  await form.getByLabel('What is missing').fill('An empty file is lost.');
  await form.getByRole('button', { name: 'Send back' }).click();
  // the branch has no test file, so in-progress is the Tests step
  await expect(panel.getByText(/Step 4 · Tests/)).toBeVisible();
  await expect(page.getByText('An empty file is lost.')).toBeVisible();
  const th = (await (await request.get(`/api/issues/${id}`)).json()) as { labels: string[] };
  expect(th.labels).toContain('status:in-progress');
  expect(errs).toEqual([]);
});

// here, not in cycle.spec.ts: that board has plans-in-pr = false
test('the Plan record: its title, and the pull request that holds it with its reviews', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E plan pull', ['status=ready']);
  const short = made.id.slice(0, 7);
  const branch = `feat/${short}-planpr`;
  const index = { ...env, GIT_INDEX_FILE: join(tmpdir(), `e2e-index-planpr-${short}`) };
  const idx = (args: string[]) => execFileSync('git', args, { cwd: join(process.env.E2E_DIR ?? '', 'verify'), env: index }).toString().trim();
  idx(['read-tree', 'refs/remotes/origin/main']);
  idx(['update-index', '--add', '--cacheinfo', `100644,${git(['hash-object', '-w', '--stdin'], `---\nissue: ${short}\nstatus: draft\n---\n# Save & load\n\nOne call.\n`)},docs/src/implementation-plans/${short}.md`]);
  const head = git(['commit-tree', idx(['write-tree']), '-p', 'refs/remotes/origin/main', '-m', 'a plan']);
  git(['update-ref', `refs/heads/${branch}`, head]);
  git(['update-ref', `refs/remotes/origin/${branch}`, head]);
  await act(request, made.id, 'open-pull', { branch });

  await page.goto(`/#/issues/${made.id}?step=plan`);
  const plan = page.getByRole('region', { name: 'The cycle' }).getByRole('group', { name: 'Plan: the record' });
  await expect(plan.getByTestId('plan-title')).toHaveText('Save & load');
  await expect(plan.getByText('Save & load')).toHaveCount(1);
  await expect(plan.getByText('One call.')).toBeVisible();
  await expect(plan.getByTestId('plan-pull')).toHaveText(/^The plan is in pull request #\d+ open, no reviews\.$/);
  expect(errs).toEqual([]);
});

test('the Review record names the agent that reviewed, and says if it is independent', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E agents', ['status=in-review']);
  const branch = `feat/${made.id.slice(0, 7)}-agents`;
  const tree = git(['rev-parse', 'refs/remotes/origin/main^{tree}']);
  const head = git(['commit-tree', tree, '-p', 'refs/remotes/origin/main', '-m', 'the work', '-m', 'Agent: coder (m1)']);
  git(['update-ref', `refs/heads/${branch}`, head]);
  await act(request, made.id, 'review', { state: 'APPROVE', body: 'I read the diff.', agent: 'reviewer', model: 'm2' });
  await page.goto(`/#/issues/${made.id}?step=review`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await expect(panel.getByTestId('cycle-last-review')).toContainText('Approved by the reviewer agent (m2), for ');
  await expect(panel.getByTestId('cycle-independence')).toHaveText('Independent: coder agent (m1) wrote the code.');
  await expect(page.getByTestId('by-agent')).toHaveText('by the reviewer agent (m2)');
  expect(errs).toEqual([]);
});

test('a bug: ticked suites run together, a verdict opens what it printed, and the test is red before the fix', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E red before green', ['status=in-progress']);
  const short = made.id.slice(0, 7);
  expect((await request.patch(`/api/issues/${made.id}`, { data: { labels: { add: ['bug'] } } })).ok()).toBeTruthy();
  const added = commitOn('refs/remotes/origin/main', `${short}_test.go`, 'package x\n');
  git(['update-ref', `refs/heads/fix/${short}-red`, commitOn(added, `${short}-fix.txt`, 'fixed\n')]);
  await page.goto(`/#/issues/${made.id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  const suites = panel.getByRole('list', { name: 'Suites at the head' });
  await suites.getByRole('checkbox', { name: 'Run e2e' }).check();
  await suites.getByRole('checkbox', { name: 'Run unit' }).check();
  await panel.getByRole('button', { name: 'Run the 2 ticked' }).click();
  await expect(suites).toContainText('unit: PASSED', { timeout: 30_000 });
  await expect(suites).toContainText('e2e: PASSED');
  // the same suite, where the test was added
  await expect(panel).toContainText(`at ${added.slice(0, 7)}, where the test was added. Run it there`);
  await panel.getByRole('button', { name: 'Run the ticked before the fix' }).click();
  await expect(panel).toContainText('It failed there, as it must.', { timeout: 30_000 });
  const before = panel.getByRole('list', { name: 'Before the fix' });
  await before.getByRole('listitem').filter({ hasText: 'unit' }).getByRole('button', { name: 'FAILED' }).click();
  await expect(panel.getByLabel('What the run printed')).toHaveText('the text is lost');
  expect(errs).toEqual([]);
});
