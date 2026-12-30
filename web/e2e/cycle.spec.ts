// The cycle on the issue page (experimental; api.md routes 49 and 50): its
// panel walks an issue through its steps with the server's actions, opens
// and merges a branch's pull request on the (fake) forge, and the Work
// page's Review and Sign off land on working controls.
import { expect, test } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, renameSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { errors, identity, issue, setPrivate, showAll } from './board';

const repo = () => join(process.env.E2E_DIR ?? '', 'repo');
const git = (...args: string[]) =>
  execFileSync('git', args, { cwd: repo(), env: { ...process.env, GIT_AUTHOR_NAME: 'E2E', GIT_AUTHOR_EMAIL: 'e2e@example.com', GIT_COMMITTER_NAME: 'E2E', GIT_COMMITTER_EMAIL: 'e2e@example.com' } })
    .toString()
    .trim();

// a branch on origin with a test file, made with plumbing alone: the
// working tree (and the board's file there) is left as it is
function pushedBranch(name: string) {
  const blob = execFileSync('git', ['hash-object', '-w', '--stdin'], { cwd: repo(), input: 'package x\n' }).toString().trim();
  const tree = execFileSync('git', ['mktree'], { cwd: repo(), input: `${git('ls-tree', 'HEAD')}\n100644 blob ${blob}\tx_test.go\n` }).toString().trim();
  const commit = git('commit-tree', tree, '-p', 'HEAD', '-m', 'a test');
  git('update-ref', `refs/heads/${name}`, commit);
  git('update-ref', `refs/remotes/origin/${name}`, commit);
  return commit;
}

// a branch on origin holding a file at path, made with plumbing alone
function pushedFile(name: string, path: string, text: string) {
  const blob = execFileSync('git', ['hash-object', '-w', '--stdin'], { cwd: repo(), input: text }).toString().trim();
  const env = { ...process.env, GIT_INDEX_FILE: join(tmpdir(), `e2e-index-${name.replace(/\W/g, '-')}`) };
  const run = (...args: string[]) => execFileSync('git', args, { cwd: repo(), env }).toString().trim();
  run('read-tree', 'HEAD');
  run('update-index', '--add', '--cacheinfo', `100644,${blob},${path}`);
  const commit = git('commit-tree', run('write-tree'), '-p', 'HEAD', '-m', 'a plan');
  git('update-ref', `refs/heads/${name}`, commit);
  git('update-ref', `refs/remotes/origin/${name}`, commit);
}

test('the step bar shows each step’s record: the plan before its step, a past step read only', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E cycle records', ['status=ready']);
  expect((await request.patch(`/api/issues/${made.id}`, { data: { body: '- [ ] it reads\n' } })).ok()).toBeTruthy();
  const cyc = (await (await request.get(`/api/issues/${made.id}/cycle`)).json()) as { version: string; evidence: { stages?: { plans?: string } } };
  const th = (await (await request.get(`/api/issues/${made.id}`)).json()) as { number?: string };
  const plans = cyc.evidence.stages?.plans || 'docs/src/implementation-plans';
  pushedFile(`feat/${made.id.slice(0, 7)}-records`, `${plans}/e2e-records-${made.id.slice(0, 7)}.md`, `---\nissue: ${th.number ?? made.id.slice(0, 7)}\nstatus: draft\n---\n\nRead every step.\n`);

  await page.goto(`/#/issues/${made.id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await expect(panel.getByText('Step 2 · Risk')).toBeVisible();
  await expect(panel.getByRole('link', { name: /^2 Risk$/ })).toHaveAttribute('aria-current', 'step');
  // the plan's text, readable at Risk. Another step offers no action.
  await panel.getByRole('link', { name: /^3 Plan$/ }).click();
  const plan = panel.getByRole('group', { name: 'Plan: the record' });
  await expect(plan.getByText('Read every step.')).toBeVisible();
  await expect(panel.getByRole('radio', { name: 'Low' })).toHaveCount(0);
  await plan.getByRole('button', { name: 'Back to the current step' }).click();
  await expect(panel.getByRole('radio', { name: 'Low' })).toBeVisible();
  // a past step: its record, read only. A click on the current step gives the actions back.
  await panel.getByRole('link', { name: /^1 Intent$/ }).click();
  await expect(panel.getByRole('group', { name: 'Intent: the record' }).getByText('it reads')).toBeVisible();
  await expect(panel.getByRole('radio', { name: 'Low' })).toHaveCount(0);
  await panel.getByRole('link', { name: /^2 Risk$/ }).click();
  await expect(panel.getByRole('radio', { name: 'Low' })).toBeVisible();
  expect(errs).toEqual([]);
});

test('the acceptance criteria as rows: pasted, changed, and the rest of the description stays', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E criteria rows', ['status=ready']);
  expect((await request.patch(`/api/issues/${made.id}`, { data: { body: 'Why it matters.\n' } })).ok()).toBeTruthy();
  const body = async () => ((await (await request.get(`/api/issues/${made.id}`)).json()) as { events: { body: string }[] }).events[0]!.body;

  await page.goto(`/#/issues/${made.id}`);
  const rows = page.getByRole('form', { name: 'The acceptance criteria, one a row' });
  // a list pasted: a row a line
  await rows.getByLabel('Criterion 1', { exact: true }).evaluate((el) => {
    const data = new DataTransfer();
    data.setData('text/plain', '- [ ] it folds\n* it opens\n\n3. it prints');
    el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: data, bubbles: true, cancelable: true }));
  });
  await expect(rows.getByRole('textbox')).toHaveCount(3);
  await rows.getByRole('button', { name: 'Remove criterion 2' }).click();
  await rows.getByLabel('Criterion 2', { exact: true }).press('Enter');
  await rows.getByLabel('Criterion 3', { exact: true }).fill('it is quick');
  await rows.getByRole('button', { name: 'Save the criteria' }).click();
  const panel = page.getByRole('region', { name: 'The cycle' });
  await expect(panel.getByText('Step 2 · Risk')).toBeVisible();
  const heading = '\n\n## It works\n\n';
  expect(await body()).toBe(`Why it matters.${heading}- [ ] it folds\n- [ ] it prints\n- [ ] it is quick\n`);

  // changed after, at its step
  await panel.getByRole('link', { name: /^1 Intent$/ }).click();
  await expect(panel.getByRole('list', { name: 'The acceptance criteria' }).getByRole('listitem')).toHaveCount(3);
  await panel.getByRole('button', { name: 'Edit the criteria' }).click();
  await expect(rows.getByRole('button', { name: 'Save the criteria' })).toBeDisabled(); // nothing changed
  await rows.getByLabel('Criterion 2', { exact: true }).fill('it prints on A4');
  await rows.getByRole('button', { name: 'Save the criteria' }).click();
  await expect.poll(body).toBe(`Why it matters.${heading}- [ ] it folds\n- [ ] it prints on A4\n- [ ] it is quick\n`);
  expect(errs).toEqual([]);
});

test('the plan sent back with a comment, then approved', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E cycle send back', ['status=ready']);
  expect((await request.patch(`/api/issues/${made.id}`, { data: { body: '- [ ] it reads\n' } })).ok()).toBeTruthy();
  const cyc = (await (await request.get(`/api/issues/${made.id}/cycle`)).json()) as { version: string; evidence: { stages?: { plans?: string } } };
  const th = (await (await request.get(`/api/issues/${made.id}`)).json()) as { number?: string };
  const plans = cyc.evidence.stages?.plans || 'docs/src/implementation-plans';
  pushedFile(`feat/${made.id.slice(0, 7)}-back`, `${plans}/e2e-back-${made.id.slice(0, 7)}.md`, `---\nissue: ${th.number ?? made.id.slice(0, 7)}\nstatus: draft\n---\n\nOne line to change.\n`);
  // the risk through the cycle's own action: the e2e board has no risk field of its own
  const risk = await request.post(`/api/issues/${made.id}/cycle/set-risk`, { data: { risk: 'normal' }, headers: { 'If-Match': `"${cyc.version}"` } });
  expect(risk.ok(), await risk.text()).toBeTruthy();

  await page.goto(`/#/issues/${made.id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await expect(panel.getByText(/Step 3 · Plan/)).toBeVisible();
  // the reviewer changes the plan itself: one commit on its branch
  await panel.getByRole('button', { name: 'Edit the plan' }).click();
  const editor = panel.getByRole('form', { name: 'Edit the plan' });
  await expect(editor.getByLabel('The plan', { exact: true })).toHaveValue('One line to change.\n');
  await editor.getByLabel('The plan', { exact: true }).fill('One line, changed in the page.');
  await editor.getByRole('button', { name: 'Save the plan' }).click();
  await expect(panel.getByText('One line, changed in the page.')).toBeVisible();
  await expect(editor).toHaveCount(0);
  expect(git('log', '-1', '--format=%s', `feat/${made.id.slice(0, 7)}-back`)).toBe('Edit the plan');
  await expect(panel.getByText(/, status draft/)).toBeVisible();
  await panel.getByRole('button', { name: 'Send back with a comment' }).click();
  await panel.getByLabel('What to change in the plan').fill('Say which line.');
  await panel.getByRole('button', { name: 'Send back', exact: true }).click();
  await expect(panel.getByTestId('plan-return')).toContainText('Sent back by');
  await expect(panel.getByText('Say which line.')).toBeVisible();
  await expect(panel.getByText(/Step 3 · Plan/)).toBeVisible();
  await panel.getByRole('button', { name: 'Approve the plan' }).click();
  await expect(panel.getByText(/Step 4 · Tests/)).toBeVisible();
  expect(errs).toEqual([]);
});

test('the issue page walks the cycle: no criteria, the risk, the start', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E cycle walk', ['status=ready']);
  await page.goto(`/#/issues/${made.id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await expect(panel.getByText(/Step 1 · Intent/)).toBeVisible();
  await expect(panel.getByRole('form', { name: 'The acceptance criteria, one a row' })).toBeVisible();
  await panel.getByRole('button', { name: 'Accept without criteria' }).click();
  await expect(panel.getByText('Step 2 · Risk')).toBeVisible();
  await expect(page.getByText('Accepted without acceptance criteria')).toBeVisible();
  await panel.getByRole('radio', { name: 'Low' }).check();
  await panel.getByRole('button', { name: 'Set the risk: low' }).click();
  await expect(panel.getByText(/Step 3 · Plan/)).toBeVisible();
  await panel.getByRole('button', { name: 'Start: move to in-progress' }).click();
  await expect(panel.getByText(/Step 4 · Tests/)).toBeVisible();
  await expect(panel.getByTestId('cycle-waits')).toHaveText('Anyone to write the tests.');
  // the status moved with it, on the issue itself
  const th = (await (await request.get(`/api/issues/${made.id}`)).json()) as { labels: string[] };
  expect(th.labels).toContain('status:in-progress');
  expect(errs).toEqual([]);
});

test('a branch’s pull request opened and merged from the issue page', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E cycle pull', ['status=in-progress']);
  const branch = `feat/${made.id.slice(0, 7)}-pull`;
  pushedBranch(branch);
  await page.goto(`/#/issues/${made.id}`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await expect(panel.getByText(/Step 5 · Code/)).toBeVisible();
  await panel.getByRole('button', { name: `Open a pull request from ${branch}` }).click();
  const pr = panel.getByRole('group', { name: 'Pull request' });
  await expect(pr.getByRole('link', { name: '#1 open' })).toBeVisible();
  await pr.getByRole('button', { name: 'Edit' }).click();
  await pr.getByLabel("The pull request's title").fill('E2E cycle pull, edited');
  await pr.getByRole('button', { name: 'Save' }).click();
  await expect(pr.getByText('E2E cycle pull, edited')).toBeVisible();
  await pr.getByRole('button', { name: 'Merge #1' }).click();
  await expect(pr.getByRole('link', { name: '#1 merged' })).toBeVisible();
  expect(errs).toEqual([]);
});

test('the Work page’s Review and Sign off land on working controls', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const before = (await (await request.get('/api/config')).json()) as { text: string; version: string };
  const statuses = ['backlog', 'ready', 'in-progress', 'in-review', 'qa', 'done'];
  const on = await request.patch('/api/config', { data: { set: { 'fields.status.options': statuses } }, headers: { 'If-Match': `"${before.version}"` } });
  expect(on.ok(), await on.text()).toBeTruthy();
  try {
    const made = await issue(request, 'E2E cycle review', ['status=in-review']);
    const body = { body: '## it works\n- [ ] it saves\n' };
    expect((await request.patch(`/api/issues/${made.id}`, { data: body })).ok()).toBeTruthy();

    await page.goto('/#/work?who=team');
    await expect(page.getByRole('heading', { name: /^Needs you/ })).toBeVisible({ timeout: 30_000 });
    await showAll(page);
    const row = page.locator('main tr', { hasText: 'E2E cycle review' });
    await row.getByRole('link', { name: 'Review', exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`/issues/${made.id}`));
    const panel = page.getByRole('region', { name: 'The cycle' });
    await panel.getByLabel('Your review', { exact: true }).fill('Reads well: one save, one test.');
    await panel.getByRole('button', { name: 'Submit the review' }).click();
    await expect(page.getByText('Reads well: one save, one test.').last()).toBeVisible();

    // to validation: Work's Sign off, then the criterion, a run, the sign-off
    expect((await request.patch(`/api/issues/${made.id}`, { data: { set: ['status=qa'] } })).ok()).toBeTruthy();
    await page.goto('/#/work?who=team');
    await expect(page.getByRole('heading', { name: /^Needs you/ })).toBeVisible({ timeout: 30_000 });
    await showAll(page);
    await page.locator('main tr', { hasText: 'E2E cycle review' }).getByRole('link', { name: 'Sign off qa', exact: true }).click();
    await expect(page).toHaveURL(new RegExp(`/issues/${made.id}`));
    await expect(panel.getByText(/Step 7/)).toBeVisible();
    // one screen: the question, what is left, and a sign-off that waits for it
    const answer = panel.getByTestId('verify-answer');
    await expect(answer).toHaveText('Not yet. Left to do: record a run, then look at 1 criterion.');
    await expect(panel.getByRole('button', { name: 'Sign off qa' })).toBeDisabled();
    await panel.getByRole('checkbox', { name: 'it saves' }).check();
    await expect(panel.getByText(/checked by/)).toBeVisible();
    await expect(answer).toHaveText('Not yet. Left to do: record a run.');
    // in a hurry: the reason's field opens on a click, and frees the sign-off
    await panel.getByRole('button', { name: 'Sign off anyway, and say why' }).click();
    await panel.getByLabel('Why sign off all the same').fill('the pull request ran them');
    await expect(panel.getByRole('button', { name: 'Sign off qa' })).toBeEnabled();
    await panel.getByLabel('Why sign off all the same').fill('');
    // merged on a base that declares checks: their proofs at the merged
    // commit are asked for, with a run in the page and nothing to paste
    const cyc = `**/api/issues/${made.id}/cycle`;
    await page.route(cyc, async (r) => {
      if (r.request().method() !== 'GET') return r.fallback();
      const res = await r.fetch();
      const json = { ...((await res.json()) as object), proof: { proven: false, reason: 'vet not run', checks: [{ name: 'vet', proven: false }] }, proof_at: 'e818d47aaaaaaaaa' };
      await r.fulfill({ response: res, json });
    });
    await page.reload();
    await expect(answer).toHaveText('Not yet. Left to do: run the checks.');
    await expect(panel.getByTestId('verify-unproven')).toContainText('No signed result at the merged commit e818d47: vet not run.');
    await expect(panel.getByRole('button', { name: 'Run the checks now' })).toBeVisible();
    await expect(panel.getByLabel("A run's output")).toHaveCount(0);
    await page.unroute(cyc);
    await page.reload();
    // no check declared: a run is recorded, and the answer is yes
    await panel.getByLabel("A run's output").fill('ok  example 0.1s');
    await panel.getByRole('button', { name: 'Record the run' }).click();
    await expect(answer).toHaveText('Yes. You can sign off.');
    await panel.getByRole('button', { name: 'Sign off qa' }).click();
    await expect(page.locator('.gb-ptop-state', { hasText: 'Closed' })).toBeVisible();
  } finally {
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    const back = await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } });
    expect(back.ok(), await back.text()).toBeTruthy();
  }
  expect(errs).toEqual([]);
});

test('a step has an address: the link opens it, a later step says why it is closed', async ({ page, request, context }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E step address', ['status=ready']);
  expect((await request.patch(`/api/issues/${made.id}`, { data: { body: '- [ ] it reads\n' } })).ok()).toBeTruthy();
  await page.goto(`/#/issues/${made.id}?step=verify`);
  const panel = page.getByRole('region', { name: 'The cycle' });
  await expect(panel.getByRole('group', { name: 'Verify: the record' })).toBeVisible();
  await expect(panel.getByTestId('cycle-not-open')).toHaveText('Not open yet: the issue is at Risk. Anyone to set the risk class.');
  // a click moves the address with the record; back to the current step clears it
  await panel.getByRole('link', { name: /^3 Plan$/ }).click();
  await expect(page).toHaveURL(new RegExp(`/issues/${made.id}\\?step=plan$`));
  // no plan file: where one goes, and what its front matter names
  await expect(panel.getByTestId('plan-how')).toContainText(`issue: ${made.id.slice(0, 7)}`);
  await expect(panel.getByTestId('plan-how')).toContainText('docs/src/implementation-plans/');
  await panel.getByRole('button', { name: 'Back to the current step' }).click();
  await expect(page).toHaveURL(new RegExp(`/issues/${made.id}$`));
  // a middle click is the browser's: a new tab on that step, this one unmoved
  const [tab] = await Promise.all([context.waitForEvent('page'), panel.getByRole('link', { name: /^1 Intent$/ }).click({ button: 'middle' })]);
  await expect(tab.getByRole('group', { name: 'Intent: the record' })).toBeVisible();
  await expect(page).toHaveURL(new RegExp(`/issues/${made.id}$`));
  await tab.close();
  // a step no project has opens the current one
  await page.goto(`/#/issues/${made.id}?step=nope`);
  await expect(panel.getByRole('radio', { name: 'Low' })).toBeVisible();
  // each class says what it changes, and the one picked shows before it is set
  await expect(panel.getByRole('group', { name: 'The risk class' })).toContainText('Skips the Plan step: nobody approves a plan. One review.');
  await expect(panel.getByRole('button', { name: 'Set the risk' })).toBeDisabled();
  // on a phone too, the words are beside a small button, not pushed out by it
  await page.setViewportSize({ width: 390, height: 800 });
  expect((await panel.getByRole('radio', { name: 'Low' }).boundingBox())!.width).toBeLessThan(30);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  await panel.getByRole('radio', { name: 'Structural' }).check();
  await expect(panel.getByRole('button', { name: 'Set the risk: structural' })).toBeEnabled();
  await expect(panel.getByText('Step 2 · Risk')).toBeVisible();
  expect(errs).toEqual([]);
});

test('the Security step: added in Settings, a finding, a look, and the merge that waits', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const before = (await (await request.get('/api/config')).json()) as { text: string; version: string };
  const statuses = ['backlog', 'ready', 'in-progress', 'in-review', 'qa', 'done'];
  const on = await request.patch('/api/config', { data: { set: { 'fields.status.options': statuses } }, headers: { 'If-Match': `"${before.version}"` } });
  expect(on.ok(), await on.text()).toBeTruthy();
  try {
    await page.goto('/#/settings/cycle');
    await page.getByLabel('Add a Security step after Review').check();
    await page.getByRole('checkbox', { name: 'normal' }).check();
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect.poll(async () => ((await (await request.get('/api/config')).json()) as { text: string }).text).toContain('security-risks = ["normal"]');
    expect(((await (await request.get('/api/config')).json()) as { text: string }).text).toMatch(/"review", "security"/);
    await expect(page.locator('.csb-why:visible')).toHaveText('No change to save'); // before that, the page holds who leaves it

    const made = await issue(request, 'E2E security', ['status=in-review']);
    const sha = pushedBranch(`feat/${made.id.slice(0, 7)}-security`);
    await page.goto(`/#/issues/${made.id}`);
    const panel = page.getByRole('region', { name: 'The cycle' });
    await expect(panel.getByText('Step 6 · Review')).toBeVisible();
    await panel.getByLabel('Your review').fill('One test.');
    await panel.getByRole('button', { name: 'Submit the review' }).click();
    await expect(panel.getByText('Step 7 · Security')).toBeVisible();
    await expect(panel.getByTestId('security-left')).toContainText(`nobody looked for security problems at ${sha.slice(0, 7)}`);
    const add = panel.getByRole('form', { name: 'A security finding' });
    await add.getByLabel('What is wrong').fill('The package is empty.');
    await add.getByLabel('The file, if there is one').fill('x_test.go');
    await add.getByLabel('The line in the file').fill('1');
    await add.getByRole('button', { name: 'Add the finding' }).click();
    const found = panel.getByRole('list', { name: 'The findings' }).getByRole('listitem');
    await expect(found).toContainText('High, open, x_test.go:1');
    // everyone can read this origin, so the finding stays in this clone, and no comment has it
    await expect(found.getByTestId('only-here')).toHaveText('Only in this clone. Your team does not see it.');
    await expect(panel.getByTestId('kept-here')).toContainText('Kept only in this clone, because origin is public. If the clone is deleted, the finding is lost.');
    await expect(panel.getByTestId('kept-here')).toContainText('/board/security/');
    await expect(panel.getByText('Others can merge without seeing this.')).toBeVisible();
    const comments = async () => JSON.stringify(((await (await request.get(`/api/issues/${made.id}`)).json()) as { events: unknown }).events);
    expect(await comments()).not.toContain('The package is empty.');
    // a refused one keeps the text typed
    await page.route('**/cycle/security-finding', (r) => r.fulfill({ status: 500, json: { error: { code: 'internal', message: 'the disk is full' } } }), { times: 1 });
    await add.getByLabel('What is wrong').fill('A second one.');
    await add.getByRole('button', { name: 'Add the finding' }).click();
    await expect(panel.getByText('the disk is full')).toBeVisible();
    await expect(add.getByLabel('What is wrong')).toHaveValue('A second one.');
    await add.getByLabel('What is wrong').fill('');
    await found.getByRole('button', { name: 'x_test.go:1' }).click();
    await expect(panel.getByRole('region', { name: 'The diff of x_test.go' })).toContainText('package x');
    const look = panel.getByRole('form', { name: 'A security look' });
    await look.getByLabel('What you looked at').fill('The test.');
    if (process.env.SHOT) await panel.screenshot({ path: process.env.SHOT });
    await look.getByRole('button', { name: 'I looked for security problems' }).click();
    await expect(panel.getByTestId('security-left')).toHaveText('Left to do: 1 high security finding is open.');
    await found.getByRole('button', { name: 'Accept with a reason' }).click();
    await found.getByLabel('Why it is accepted').fill('It is a test.');
    await found.getByRole('button', { name: 'Accept', exact: true }).click();
    await expect(found).toContainText('High, accepted');
    await expect(panel.getByTestId('security-left')).toHaveText('Nothing left to do here.');
    await expect(panel.getByTestId('cycle-waits')).toContainText('merge the branch');

    // the Start page counts it, and names its issue
    const start = await page.context().newPage();
    await start.goto('/#/start');
    await expect(start.getByTestId('findings-here')).toContainText('1 security finding is only in this clone. If the clone goes, they go:');
    await start.getByTestId('findings-here').getByRole('link').click();
    await expect(start).toHaveURL(new RegExp(made.id));
    await start.close();

    await page.setViewportSize({ width: 360, height: 800 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  } finally {
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    const back = await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } });
    expect(back.ok(), await back.text()).toBeTruthy();
  }
  expect(errs).toEqual([]);
});

test('a scan is imported from the page, and what an agent marked fixed and a scan still reports waits for a person', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const before = (await (await request.get('/api/config')).json()) as { text: string; version: string };
  const set = { 'fields.status.options': ['backlog', 'ready', 'in-progress', 'in-review', 'qa', 'done'], 'cycle.steps': ['review', 'security'], 'cycle.security-risks': ['normal'] };
  const on = await request.patch('/api/config', { data: { set }, headers: { 'If-Match': `"${before.version}"` } });
  expect(on.ok(), await on.text()).toBeTruthy();
  try {
    const made = await issue(request, 'E2E import a scan', ['status=in-review']);
    pushedBranch(`feat/${made.id.slice(0, 7)}-scan`);
    const act = async (action: string, data: object) => {
      const r = await request.post(`/api/issues/${made.id}/cycle/${action}`, { data });
      expect(r.ok(), await r.text()).toBeTruthy();
    };
    await act('review', { state: 'APPROVE', body: 'Read.' });
    await act('security-look', { body: 'Read the test.' });
    await page.goto(`/#/issues/${made.id}`);
    const panel = page.getByRole('region', { name: 'The cycle' });
    const bring = async (text: string) => {
      const chosen = page.waitForEvent('filechooser');
      await panel.getByRole('button', { name: 'Import a scan…' }).click();
      await (await chosen).setFiles({ name: 'scan.sarif', mimeType: 'application/json', buffer: Buffer.from(text) });
    };
    const at = (uri: string) => [{ physicalLocation: { artifactLocation: { uri }, region: { startLine: 1 } } }];
    const scan = JSON.stringify({ version: '2.1.0', runs: [{ tool: { driver: { name: 'Semgrep' } }, results: [
      { ruleId: 'empty', level: 'error', message: { text: 'The <b>package</b> is empty.\n![x](https://example.com/x.png)' }, locations: at('x_test.go') },
      { ruleId: 'old', message: { text: 'Elsewhere.' }, locations: at('/src/gone.go') },
    ] }] });

    await bring('no scan');
    await expect(panel.getByText('the scan is not JSON at byte')).toBeVisible();
    await bring(scan);
    const says = panel.getByTestId('imported');
    await expect(says).toContainText('1 new finding (1 high), 1 left out.');
    await expect(says).toContainText('1 not in this repository (“Also take what this issue did not change” takes it)');
    await expect(panel.getByTestId('kept-here')).toContainText('Kept only in this clone, because origin is public.');
    const found = panel.getByRole('list', { name: 'The findings' }).getByRole('listitem');
    await expect(found).toContainText('High, open, x_test.go:1. Found by Semgrep, imported by ');
    await expect(found).toContainText('The <b>package</b> is empty.\n![x](https://example.com/x.png)\n\nSemgrep, rule empty');
    await panel.getByLabel('Also take what this issue did not change').check();
    await bring(scan);
    await expect(says).toContainText('1 new finding (1 medium), 1 already known.');
    await expect(found).toHaveCount(2);

    // an agent marks it fixed, and the scan says it is not
    const id = await found.first().getAttribute('data-finding');
    await act('settle-finding', { comment: id, state: 'fixed', agent: 'coder' });
    await expect(panel.getByTestId('security-left')).toHaveText('Nothing left to do here.');
    await bring(scan);
    await expect(says).toContainText('An agent marked it fixed: it holds the merge until a person confirms.');
    await expect(panel.getByTestId('security-left')).toHaveText('Left to do: an agent marked 1 high security finding fixed, and a scan still reports it: a person confirms.');
    await expect(found.first().getByTestId('still')).toHaveText('An agent marked this fixed, and Semgrep still reports it. A person confirms.');
    if (process.env.SHOT) await panel.screenshot({ path: process.env.SHOT });
    await page.setViewportSize({ width: 360, height: 800 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
    await found.first().getByRole('button', { name: 'I confirm that it is fixed' }).click();
    await expect(panel.getByTestId('still')).toHaveCount(0);
    await expect(panel.getByTestId('security-left')).toHaveText('Nothing left to do here.');
  } finally {
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    const back = await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } });
    expect(back.ok(), await back.text()).toBeTruthy();
  }
  expect(errs).toEqual([]);
});

test('a finding kept in this clone is published by a person who read it; Cancel publishes nothing', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const before = (await (await request.get('/api/config')).json()) as { text: string; version: string };
  const set = { 'fields.status.options': ['backlog', 'ready', 'in-progress', 'in-review', 'qa', 'done'], 'cycle.steps': ['review', 'security'], 'cycle.security-risks': ['normal'] };
  const on = await request.patch('/api/config', { data: { set }, headers: { 'If-Match': `"${before.version}"` } });
  expect(on.ok(), await on.text()).toBeTruthy();
  try {
    const made = await issue(request, 'E2E publish a finding', ['status=in-review']);
    pushedBranch(`feat/${made.id.slice(0, 7)}-publish`);
    const act = async (action: string, data: object) => {
      const r = await request.post(`/api/issues/${made.id}/cycle/${action}`, { data });
      expect(r.ok(), await r.text()).toBeTruthy();
    };
    await act('review', { state: 'APPROVE', body: 'Read.' });
    const text = 'The login page answers any name.\n\n  POST /login\n  name=' + 'x'.repeat(200);
    await page.goto(`/#/issues/${made.id}`);
    const panel = page.getByRole('region', { name: 'The cycle' });
    await expect(panel.getByText('Step 2 · Security')).toBeVisible();
    // recorded in another page: this one shows it at once (the cycle event)
    await act('security-finding', { severity: 'high', body: text });
    await expect(panel.getByTestId('only-here')).toBeVisible();
    await expect(panel.getByRole('button', { name: 'Publish all…' })).toHaveCount(0); // it is the only one
    const events = async () => ((await (await request.get(`/api/issues/${made.id}`)).json()) as { events: { body?: string }[] }).events;
    const count = (await events()).length;

    const open = panel.getByRole('button', { name: 'Publish…', exact: true });
    await open.click();
    const d = page.getByRole('dialog', { name: 'Publish this security finding?' });
    await expect(d).toContainText('This problem is not fixed yet. Publishing tells everyone.');
    await expect(d).toContainText('It cannot be undone.');
    await expect(d).toContainText('becomes a comment of the issue');
    await expect(d.locator('pre')).toHaveText(/^Security finding, high\n/);
    await expect(d.locator('pre')).toContainText(text);
    for (const width of [1280, 360]) {
      await page.setViewportSize({ width, height: 800 });
      expect(await d.evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);
    }
    await d.getByRole('button', { name: 'Cancel' }).click();
    await expect(d).toHaveCount(0);
    await expect(open).toBeFocused();
    await open.click();
    await page.keyboard.press('Escape');
    await expect(d).toHaveCount(0);
    expect(await events()).toHaveLength(count);

    // it was fixed meanwhile, unseen by this page: refused, and shown again as it is now
    await open.click();
    await page.route('**/cycle/publish-findings', (r) => r.continue({ postData: { shown: 'what an older page showed' } }), { times: 1 });
    await d.getByRole('button', { name: 'Publish', exact: true }).click();
    await expect(d.getByRole('alert')).toContainText('Not published.');
    expect(await events()).toHaveLength(count);
    await d.getByRole('button', { name: 'Publish', exact: true }).click();
    await expect(d).toHaveCount(0);
    await expect(panel.getByRole('list', { name: 'The findings' })).toContainText('The login page answers any name.');
    await expect(panel.getByTestId('only-here')).toHaveCount(0);
    expect((await events()).filter((e) => e.body?.includes(text))).toHaveLength(1);
  } finally {
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    const back = await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } });
    expect(back.ok(), await back.text()).toBeTruthy();
  }
  expect(errs).toEqual([]);
});

test('what changes while the publish dialog is open is not published unread', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const before = (await (await request.get('/api/config')).json()) as { text: string; version: string };
  const set = { 'fields.status.options': ['backlog', 'ready', 'in-progress', 'in-review', 'qa', 'done'], 'cycle.steps': ['review', 'security'], 'cycle.security-risks': ['normal'] };
  const on = await request.patch('/api/config', { data: { set }, headers: { 'If-Match': `"${before.version}"` } });
  expect(on.ok(), await on.text()).toBeTruthy();
  try {
    const made = await issue(request, 'E2E a moving dialog', ['status=in-review']);
    pushedBranch(`feat/${made.id.slice(0, 7)}-moving`);
    const act = async (action: string, data: object) => {
      const r = await request.post(`/api/issues/${made.id}/cycle/${action}`, { data });
      expect(r.ok(), await r.text()).toBeTruthy();
      return (await r.json()) as { evidence: { security?: { findings?: { id: string; text: string }[] } } };
    };
    await act('review', { state: 'APPROVE', body: 'Read.' });
    await act('security-finding', { severity: 'low', body: 'The first hole.' });
    await act('security-finding', { severity: 'low', body: 'The second hole.' });
    const comments = async () => JSON.stringify(((await (await request.get(`/api/issues/${made.id}`)).json()) as { events: unknown }).events);
    await page.goto(`/#/issues/${made.id}`);
    const found = page.getByRole('region', { name: 'The cycle' }).getByRole('list', { name: 'The findings' }).getByRole('listitem');

    // all of them, and a third comes: the dialog shows the two that were read
    await page.getByRole('button', { name: 'Publish all…' }).click();
    const d = page.locator('section[role=dialog]'); // its title moves with what it shows
    await expect(d.getByRole('heading')).toHaveText('Publish these 2 security findings?');
    const c = await act('security-finding', { severity: 'high', body: 'The third hole.' });
    await expect(found).toHaveCount(3); // the page under it has moved on
    await expect(d.getByRole('heading')).toHaveText('Publish these 2 security findings?');
    await expect(d.locator('pre')).toHaveCount(2);
    const publish = d.getByRole('button', { name: 'Publish', exact: true });
    await publish.click();
    await expect(d.getByRole('alert')).toHaveText('Not published. The findings changed. Read them again.');
    await expect(d.getByRole('heading')).toHaveText('Publish these 3 security findings?');
    await expect(d).toContainText('The third hole.');
    await expect(publish).toBeDisabled(); // a double click takes no new text
    expect(await comments()).not.toContain('hole.');
    await d.getByRole('button', { name: 'Cancel' }).click();

    // a single one, answered meanwhile
    const first = found.filter({ hasText: 'The first hole.' });
    await first.getByRole('button', { name: 'Publish…' }).click();
    await expect(d.locator('pre')).toHaveCount(1);
    const id = c.evidence.security!.findings!.find((f) => f.text === 'The first hole.')!.id;
    await act('settle-finding', { comment: id, state: 'accepted', body: 'The secret reason.' });
    await expect(first).toContainText('The secret reason.');
    await expect(d.locator('pre')).toHaveCount(1);
    await publish.click();
    await expect(d.getByRole('alert')).toContainText('The findings changed. Read them again.');
    await expect(d.locator('pre')).toHaveCount(2);
    expect(await comments()).not.toContain('The secret reason.');
    await publish.click(); // read, and pressed again
    await expect(d).toHaveCount(0);
    await expect(first.getByTestId('only-here')).toHaveCount(0);
    expect(await comments()).toContain('The secret reason.');
    expect(await comments()).not.toContain('The second hole.');
  } finally {
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    const back = await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } });
    expect(back.ok(), await back.text()).toBeTruthy();
  }
  expect(errs).toEqual([]);
});

test('a finding the board has from when it was private says that it waits, and is published from the page', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const before = (await (await request.get('/api/config')).json()) as { text: string; version: string };
  const set = { 'fields.status.options': ['backlog', 'ready', 'in-progress', 'in-review', 'qa', 'done'], 'cycle.steps': ['review', 'security'], 'cycle.security-risks': ['normal'] };
  const on = await request.patch('/api/config', { data: { set }, headers: { 'If-Match': `"${before.version}"` } });
  expect(on.ok(), await on.text()).toBeTruthy();
  try {
    const made = await issue(request, 'E2E an old finding', ['status=in-review']);
    pushedBranch(`feat/${made.id.slice(0, 7)}-old`);
    const act = async (action: string, data: object) => {
      const r = await request.post(`/api/issues/${made.id}/cycle/${action}`, { data });
      expect(r.ok(), await r.text()).toBeTruthy();
    };
    await act('review', { state: 'APPROVE', body: 'Read.' });
    await setPrivate(true);
    await act('security-finding', { severity: 'high', body: 'An old hole.' });
    await setPrivate(false);

    await page.goto(`/#/issues/${made.id}`);
    const found = page.getByRole('region', { name: 'The cycle' }).getByRole('list', { name: 'The findings' }).getByRole('listitem');
    await expect(found.getByTestId('waits')).toHaveText('This finding is in the board. A sync holds it back from github until you publish it, unless the forge is private. A git push may have sent it already.');
    await expect(found.getByTestId('only-here')).toHaveCount(0);
    await expect(found.getByRole('button').last()).toHaveText('Publish…');
    await found.getByRole('button', { name: 'Publish…' }).click();
    const d = page.getByRole('dialog', { name: 'Publish this security finding?' });
    await expect(d).toContainText('The text below is in the board already. The next sync sends it to the forges too, to everyone who can read it there.');
    await expect(d.locator('pre')).toContainText('An old hole.');
    await d.getByRole('button', { name: 'Publish', exact: true }).click();
    await expect(d).toHaveCount(0);
    await expect(found).toContainText('An old hole.');
    await expect(found.getByTestId('waits')).toHaveCount(0);
    await expect(found.getByRole('button', { name: 'Publish…' })).toHaveCount(0);
  } finally {
    await setPrivate(false);
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    const back = await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } });
    expect(back.ok(), await back.text()).toBeTruthy();
  }
  expect(errs).toEqual([]);
});

test('the Work page says which issue has a findings file that does not read, and shows the others', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  await page.route('**/api/cycle?*', async (route) => {
    const g = (await (await route.fetch()).json()) as { needs: object[]; waiting: object[] };
    const all = [...g.needs, ...g.waiting];
    return route.fulfill({ json: { needs: [{ ...all[0], problem: 'its file is damaged' }, ...all.slice(1, 3)], waiting: [], problem: 'the folder does not open' } });
  });
  await issue(request, 'E2E work one', ['status=ready']);
  await issue(request, 'E2E work two', ['status=ready']);
  await page.goto('/#/work?who=team');
  await expect(page.getByTestId('work-problem')).toHaveText('the folder does not open');
  await expect(page.getByTestId('row-problem')).toHaveText(['its file is damaged']);
  expect(await page.locator('.gb-work-action').count()).toBeGreaterThan(1);
  await page.unrouteAll({ behavior: 'wait' });
  expect(errs).toEqual([]);
});

test('a branch made from the page, its chip, and what is checked out stays', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'E2E make a branch');
  const head = git('rev-parse', 'HEAD') + git('symbolic-ref', 'HEAD');
  await page.goto(`/#/issues/${made.id}`);
  const line = page.getByRole('group', { name: "The issue's branches" });
  await line.getByRole('button', { name: 'Create a branch' }).click();
  const name = line.getByLabel("The branch's name");
  await expect(name).toHaveValue(/1-e2e-make-a-branch$/);
  const suggested = await name.inputValue();
  await name.fill('fix/something');
  await line.getByRole('button', { name: 'Create', exact: true }).click();
  await expect(line.getByRole('alert')).toContainText('does not name the issue');
  await name.fill(suggested);
  await line.getByRole('button', { name: 'Create', exact: true }).click();
  // this board's origin takes no push: the branch is made, and the page says so
  const chip = line.getByRole('button', { name: `${suggested}: new, the author’s move` });
  await expect(chip).toBeVisible();
  await expect(line.getByRole('status')).toContainText('not pushed to origin');
  expect(git('rev-parse', `refs/heads/${suggested}`)).toBe(git('rev-parse', 'main'));
  expect(git('rev-parse', 'HEAD') + git('symbolic-ref', 'HEAD')).toBe(head);
  await chip.click();
  const pop = page.getByRole('dialog', { name: suggested });
  await expect(pop).toContainText('no work on it yet');
  await expect(pop).toContainText('Only in this clone');
  await expect(pop).toContainText('No pull request');
  if (process.env.SHOT) await page.screenshot({ path: process.env.SHOT });
  await page.keyboard.press('Escape');
  await page.setViewportSize({ width: 360, height: 800 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  expect(errs).toEqual([]);
});

test('the private place: set in Settings, and a finding says who sees it', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const before = (await (await request.get('/api/config')).json()) as { text: string; version: string };
  const on = await request.patch('/api/config', {
    data: { set: { 'fields.status.options': ['backlog', 'ready', 'in-progress', 'in-review', 'qa', 'done'], 'cycle.steps': ['code', 'review', 'security', 'verify'] } },
    headers: { 'If-Match': `"${before.version}"` },
  });
  expect(on.ok(), await on.text()).toBeTruthy();
  const place = mkdtempSync(join(tmpdir(), 'gb-place-'));
  git('init', '-q', '--bare', place);
  try {
    await page.goto('/#/settings/cycle');
    const form = page.getByRole('region', { name: 'The private place' });
    await form.getByLabel('Its address').fill('https://me:secret@github.com/o/findings.git');
    await form.getByRole('button', { name: 'Save the place' }).click();
    await expect(page.getByRole('alert').filter({ hasText: 'a login in it' })).toBeVisible();
    await form.getByLabel('Its address').fill('https://github.com/o/findings.git');
    // the base branch has none, so this machine's own setting counts
    git('config', 'board.findings', place);
    git('config', 'board.findings-private', 'true');
    await form.getByRole('button', { name: 'Save the place' }).click();
    await expect(form.getByTestId('place-counts')).toContainText(place);
    expect(((await (await request.get('/api/config')).json()) as { text: string }).text).toContain('findings = "https://github.com/o/findings.git"');

    const made = await issue(request, 'E2E private place', ['status=in-review']);
    pushedBranch(`feat/${made.id.slice(0, 7)}-place`);
    await page.goto(`/#/issues/${made.id}?step=security`);
    const panel = page.getByRole('region', { name: 'The cycle' });
    const kept = await request.post(`/api/issues/${made.id}/cycle/security-finding`, { data: { severity: 'low', body: 'It says too much.' }, headers: { 'If-Match': `"${((await (await request.get(`/api/issues/${made.id}/cycle`)).json()) as { version: string }).version}"` } });
    expect(kept.ok(), await kept.text()).toBeTruthy();
    expect(((await kept.json()) as { kept_here: { place: string } }).kept_here.place).toBe(place);
    await expect(panel.getByTestId('only-here')).toHaveText(`In the private place ${place}. Who can read it sees this.`);
    expect(git('--git-dir', place, 'for-each-ref')).toContain(`refs/board/finding/${made.id}`);
    // the place is away: the next one waits here, and the page says so
    renameSync(place, `${place}.away`);
    const alone = await request.post(`/api/issues/${made.id}/cycle/security-finding`, { data: { severity: 'low', body: 'Another one.' }, headers: { 'If-Match': `"${((await (await request.get(`/api/issues/${made.id}/cycle`)).json()) as { version: string }).version}"` } });
    expect(alone.ok(), await alone.text()).toBeTruthy();
    await expect(panel.getByTestId('only-here').filter({ hasText: 'Only in this clone until the private place answers.' })).toHaveCount(1);
    await expect(panel.getByTestId('place-problem')).toContainText('Last read:');
  } finally {
    git('config', '--unset-all', 'board.findings');
    git('config', '--unset-all', 'board.findings-private');
    const now = (await (await request.get('/api/config')).json()) as { version: string };
    expect((await request.put('/api/config', { data: { text: before.text }, headers: { 'If-Match': `"${now.version}"` } })).ok()).toBeTruthy();
  }
  expect(errs).toEqual([]);
});
