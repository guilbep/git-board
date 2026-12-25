// One issue sent from its page (da3bdbf): the forge popover's Send now
// runs POST /api/sync with the issue, which asks what it sends (the dialog
// is sendask.spec.ts's); a yes confirms that summary alone, the button says
// the run goes, then the popover says what was sent, and the icon's count goes once the
// issue is read again. The test answers the issue's forges and the run
// (the run of one issue itself is surface/http's TestSyncOneIssue and
// app's TestSyncForgesOneIssue), so no other spec sees them.
import { expect, test } from '@playwright/test';
import { errors, identity, issue } from './board';

test('Send now sends this one issue and says it', async ({ page, request }) => {
  const errs = errors(page);
  await identity(request);
  const made = await issue(request, 'Sent alone');
  const github = { name: 'GitHub', url: 'https://github.com/o/r/issues/5', number: '5' };
  let sent = false;
  const posts: unknown[] = [];
  // the issue on GitHub, its description waiting there until the run
  await page.route(new RegExp(`/api/issues/${made.id}(\\?.*)?$`), async (r) => {
    if (r.request().method() !== 'GET') return r.continue();
    // asked whole each time: a 304 has no body to answer from
    const res = await r.fetch({ headers: { ...r.request().headers(), 'if-none-match': '' } });
    const th = await res.json();
    th.forges = [github];
    if (!sent) th.events = th.events.map((e: { kind: string }) => (e.kind === 'created' ? { ...e, pending: ['GitHub'] } : e));
    return r.fulfill({ response: res, json: th });
  });
  const sending = { id: 'SUMMARY1', words: { places: [{ where: 'gh · GitHub · o/r', readers: 'private', says: ['1 issue changed'], writes: [], more: 0 }], left: [], question: 'Send?' } };
  const run = { id: '901', scope: 'forges', way: 'push', dry_run: false, issue: made.id, started_at: new Date().toISOString(), steps: [], tallies: [] };
  let release = () => {};
  const held = new Promise<void>((ok) => (release = ok));
  await page.route('**/api/sync', async (r) => {
    const m = r.request().method();
    if (m === 'POST') {
      posts.push(r.request().postDataJSON());
      if (posts.length === 1) return r.fulfill({ status: 202, json: { ...run, id: '900', state: 'running', checking: true } });
      return r.fulfill({ status: 202, json: { ...run, state: 'running' } });
    }
    if (m !== 'GET') return r.continue();
    if (posts.length > 1) await held; // the run goes until the test lets it end
    const res = await r.fetch();
    const st = await res.json();
    if (posts.length === 1) st.run = { ...run, id: '900', state: 'asks', checking: true, sending };
    if (posts.length > 1) {
      sent = true;
      st.run = { ...run, state: 'done', ended_at: new Date().toISOString(), report: { created: 0, updated: 0, unchanged: 0, posted: 0, pushed: 1 } };
    }
    return r.fulfill({ response: res, json: st });
  });

  await page.goto(`/#/issues/${made.id}`);
  await page.getByRole('button', { name: 'GitHub #5: 1 change waits to be sent' }).click();
  const pop = page.getByRole('dialog', { name: 'On the forges' });
  await expect(pop.getByText('Waiting changes go out at the next')).toBeVisible();
  await pop.getByRole('button', { name: 'Send now' }).click();
  const asks = page.getByRole('dialog', { name: 'Send these changes?' });
  await expect(asks).toContainText('gh · GitHub · o/r · private');
  expect(sent).toBe(false);
  await asks.getByRole('button', { name: 'Send', exact: true }).click();
  await expect(asks).toHaveCount(0);
  await expect(pop.getByRole('button', { name: 'Sending…' })).toBeDisabled();
  await expect(pop.getByRole('button', { name: 'Refresh' })).toBeDisabled();
  release();
  await expect(pop.getByRole('status')).toHaveText('Sent: 1 change.');
  expect(posts).toEqual([{ scope: 'forges', way: 'push', issue: made.id }, { confirm: 'SUMMARY1' }]);
  // the issue read again: nothing waits, the count is gone
  await expect(page.getByRole('button', { name: 'GitHub #5: in sync' })).toBeVisible();
  // a read still in flight ends before the test does: its route.fetch,
  // cut by the test's end, would fail the next test
  await page.unrouteAll({ behavior: 'wait' });
  expect(errs).toEqual([]);
});
