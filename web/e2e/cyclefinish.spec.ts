// The cycle's end from the page (3c197ac): a person with no agent and no
// terminal finishes the issue. Update the branch when the base moved,
// Push the branch when origin lacks commits, a failed check of the pull
// request said in words with its run, the Review record, the suites.
// The e2e origin (git@github.com:o/r.git) is never reached: a fetch or a
// push refuses, and the page says why.
import { expect, test } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { join } from 'node:path';
import { errors, identity, issue } from './board';

const repo = () => join(process.env.E2E_DIR ?? '', 'repo');
const git = (...args: string[]) =>
  execFileSync('git', args, { cwd: repo(), env: { ...process.env, GIT_AUTHOR_NAME: 'E2E', GIT_AUTHOR_EMAIL: 'e2e@example.com', GIT_COMMITTER_NAME: 'E2E', GIT_COMMITTER_EMAIL: 'e2e@example.com' } })
    .toString()
    .trim();

// a branch with a test file, made with plumbing alone (cycle.spec.ts's
// pushedBranch): on origin as git knows it when pushed, else here alone
function branchAt(name: string, pushed = true) {
  const blob = execFileSync('git', ['hash-object', '-w', '--stdin'], { cwd: repo(), input: 'package x\n' }).toString().trim();
  const tree = execFileSync('git', ['mktree'], { cwd: repo(), input: `${git('ls-tree', 'HEAD')}\n100644 blob ${blob}\tx_test.go\n` }).toString().trim();
  const commit = git('commit-tree', tree, '-p', 'HEAD', '-m', 'a test');
  git('update-ref', `refs/heads/${name}`, commit);
  if (pushed) git('update-ref', `refs/remotes/origin/${name}`, commit);
  return commit;
}

test('the base moved: the panel offers Update the branch, and says why it did not', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E finish update', ['status=in-progress']);
  branchAt(`feat/${made.id.slice(0, 7)}-update`);
  // the shared repository's base stays where it is: the cycle's read says the branch is behind
  await page.route(`**/api/issues/${made.id}/cycle`, async (route) => {
    const res = await route.fetch();
    const c = await res.json();
    c.behind = 1;
    await route.fulfill({ response: res, json: c });
  });
  await page.goto(`/#/issues/${made.id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  const update = panel.getByRole('group', { name: 'Update the branch' });
  await expect(update.getByTestId('cycle-update')).toContainText('Update the branch merges');
  await update.getByRole('button', { name: 'Update the branch' }).click();
  // origin is out of reach here: the fetch refuses, and the page says so
  await expect(panel.getByRole('alert')).toContainText('not fetched from origin');
  await expect(panel.getByRole('group', { name: 'The files in conflict' })).toHaveCount(0);
  expect(errs).toEqual([]);
  await page.unrouteAll({ behavior: 'ignoreErrors' }); // a read still in flight ends with the test
});

test('commits here that origin lacks: the panel counts them and offers Push the branch', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E finish push', ['status=in-progress']);
  const branch = `feat/${made.id.slice(0, 7)}-push`;
  const first = branchAt(branch);
  // one more commit here alone
  const next = git('commit-tree', `${first}^{tree}`, '-p', first, '-m', 'one more');
  git('update-ref', `refs/heads/${branch}`, next, first);
  await page.goto(`/#/issues/${made.id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  const push = panel.getByRole('group', { name: 'Push the branch' });
  await expect(push.getByTestId('cycle-ahead')).toHaveText('1 commit here is not on origin yet.');
  await push.getByRole('button', { name: 'Push the branch' }).click();
  // origin is out of reach here: git's reason is said
  await expect(panel.getByRole('alert')).toContainText('not pushed to origin');
  expect(errs).toEqual([]);
  await page.unrouteAll({ behavior: 'ignoreErrors' }); // a read still in flight ends with the test
});

// the e2e GitHub reports no checks: the cycle's read is given a pull
// request with a failed one, as GitHub answers it
const redPR = (head: string) => ({
  number: 41, url: 'https://github.com/o/r/pull/41', state: 'OPEN', draft: false, title: 'E2E finish red', base: 'main', head, author: 'e2e',
  decision: '', mergeable: 'MERGEABLE', merge_state: 'UNSTABLE', reviews: [], requested: [], can_merge: true, checking: false, waits: [],
  checks: [{ name: 'e2e', state: 'failure', required: false, url: 'https://github.com/o/r/actions/runs/7/job/8' }, { name: 'lint', state: 'success', required: false }],
});

test('a failed check of the pull request: said in words, its run, Run it again, and Merge not the main action', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E finish red', ['status=in-progress']);
  const head = branchAt(`feat/${made.id.slice(0, 7)}-red`);
  await page.route(`**/api/issues/${made.id}/cycle`, async (route) => {
    const res = await route.fetch();
    const c = await res.json();
    c.evidence.pr = redPR(head);
    await route.fulfill({ response: res, json: c });
  });
  await page.goto(`/#/issues/${made.id}`);
  const pr = page.getByRole('region', { name: 'The cycle' }).getByRole('group', { name: 'Pull request' });
  await expect(pr.getByRole('link', { name: 'e2e' })).toHaveAttribute('href', 'https://github.com/o/r/actions/runs/7/job/8');
  const red = pr.getByRole('group', { name: 'The check e2e failed' });
  await expect(red.getByTestId('cycle-red')).toHaveText('The check e2e failed on GitHub. The forge allows the merge all the same.');
  await expect(red.getByRole('link', { name: 'Open the run' })).toHaveAttribute('href', 'https://github.com/o/r/actions/runs/7/job/8');
  await expect(red.getByRole('button', { name: 'Run it again' })).toBeEnabled();
  const merge = pr.getByRole('button', { name: 'Merge #41' });
  await expect(merge).toBeEnabled();
  await expect(merge).not.toHaveClass(/gb-btn-primary/);
  expect(errs).toEqual([]);
  await page.unrouteAll({ behavior: 'ignoreErrors' }); // a read still in flight ends with the test
});

test('the Review record: the last verdict, who, at which commit, and the commits after it', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E finish review', ['status=in-progress']);
  const branch = `feat/${made.id.slice(0, 7)}-review`;
  const head = branchAt(branch);
  const cyc = (await (await request.get(`/api/issues/${made.id}/cycle`)).json()) as { version: string };
  const rev = await request.post(`/api/issues/${made.id}/cycle/review`, { data: { state: 'APPROVE', body: 'One test, one change: reads well.' }, headers: { 'If-Match': `"${cyc.version}"` } });
  expect(rev.ok(), await rev.text()).toBeTruthy();
  // the branch moves on after the review
  const next = git('commit-tree', `${head}^{tree}`, '-p', head, '-m', 'after the review');
  git('update-ref', `refs/heads/${branch}`, next, head);
  git('update-ref', `refs/remotes/origin/${branch}`, next, head);
  await page.goto(`/#/issues/${made.id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await panel.getByRole('link', { name: /^6 Review$/ }).click();
  const record = panel.getByRole('group', { name: 'Review: the record' });
  await expect(record.getByTestId('cycle-last-review')).toContainText(`at ${head.slice(0, 7)}. 1 commit came after.`);
  await expect(record.getByTestId('cycle-last-review')).toContainText('Approved by ');
  await expect(record.getByText('One test, one change: reads well.')).toBeVisible();
  expect(errs).toEqual([]);
  await page.unrouteAll({ behavior: 'ignoreErrors' }); // a read still in flight ends with the test
});

test('the suites under the checks: each with its verdict, and Run <name> for one not proven', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E finish suites', ['status=in-progress']);
  branchAt(`feat/${made.id.slice(0, 7)}-suites`);
  // the e2e base declares no suites: the cycle's read is given two, as the server answers them
  await page.route(`**/api/issues/${made.id}/cycle`, async (route) => {
    const res = await route.fetch();
    const c = await res.json();
    c.suites = [
      { name: 'ci', key: 'k1', proven: true, verdict: 'PASSED', signer: 'guilbep' },
      { name: 'e2e', key: 'k2', proven: false },
    ];
    await route.fulfill({ response: res, json: c });
  });
  let asked: unknown = null;
  await page.route(`**/api/issues/${made.id}/tests/run`, async (route) => {
    asked = route.request().postDataJSON();
    await route.fulfill({ status: 409, json: { code: 'busy', message: 'the checks of another issue run: try again once they end' } });
  });
  await page.goto(`/#/issues/${made.id}`);
  const list = page.getByRole('region', { name: 'The cycle' }).getByRole('list', { name: 'Suites at the head' });
  await expect(list.getByText('ci: PASSED, signed by guilbep')).toBeVisible();
  await expect(list.getByText('e2e: not run')).toBeVisible();
  await list.getByRole('checkbox', { name: 'Run e2e' }).check();
  await page.getByRole('region', { name: 'The cycle' }).getByRole('button', { name: 'Run e2e' }).click();
  // a second run while one is busy: the server's 409 is said
  await expect(page.getByRole('region', { name: 'The cycle' }).getByRole('alert')).toContainText('try again once they end');
  expect(asked).toEqual({ names: ['e2e'] });
  expect(errs).toEqual([]);
  await page.unrouteAll({ behavior: 'ignoreErrors' }); // a read still in flight ends with the test
});
