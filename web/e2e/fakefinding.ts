// An issue at the security step with one finding that is only in this
// clone, answered by the test: for interactions.ts, whose board may be a
// kept one. The server's own answer is cycle.spec.ts's.
import type { Page } from '@playwright/test';

export async function fakeFinding(page: Page, id: string) {
  const at = '2026-07-01T10:00:00Z';
  const text = 'The login page answers any name.';
  const answer = (here: boolean) => ({
    step: 2, at: 'security', of: 2, name: 'Security', stage: 'in-review', done: false, gate: '',
    waits: { what: 'look for security problems', anyone: true }, mine: true, actions: ['security-finding', 'settle-finding', 'security-look'],
    security_left: '1 high security finding is open',
    evidence: {
      security: { findings: [{ id: 'f1', severity: 'high', by: 'ana', at, text, state: 'open', ...(here && { only_here: true }) }] },
      stages: { ready: 'ready', in_progress: ['in-progress'], in_review: ['in-review'], validation: [], closing: 'done', criteria: [], kinds: {}, guessed: false,
        steps: [{ id: 'review', kind: 'review', name: 'Review' }, { id: 'security', kind: 'security', name: 'Security' }] },
    },
    ...(here && { publish: [{ finding: 'f1', question: 'Publish this security finding?', open: true, warnings: ['This problem is not fixed yet. Publishing tells everyone.', 'It cannot be undone.'], entries: [{ by: 'ana', at, text }], shown: 'S1' }] }),
  });
  let here = true;
  await page.route(`**/api/issues/${id}/cycle`, (route) => route.fulfill({ json: answer(here) }));
  await page.route(`**/api/issues/${id}/cycle/publish-findings`, (route) => {
    here = false;
    return route.fulfill({ json: answer(here) });
  });
}
