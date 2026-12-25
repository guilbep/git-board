// An issue at the security step with one finding that is only in this
// clone, and a scan of 20 more to import, answered by the test: for interactions.ts, whose board may be a
// kept one. The server's own answer is cycle.spec.ts's.
import type { Page } from '@playwright/test';

export async function fakeFinding(page: Page, id: string) {
  const at = '2026-07-01T10:00:00Z';
  const text = 'The login page answers any name.';
  const answer = (here: boolean, scanned = false) => ({
    step: 2, at: 'security', of: 2, name: 'Security', stage: 'in-review', done: false, gate: '',
    waits: { what: 'look for security problems', anyone: true }, mine: true, actions: ['security-finding', 'settle-finding', 'security-look'],
    security_left: '1 high security finding is open',
    evidence: {
      security: { findings: [{ id: 'f1', severity: 'high', by: 'ana', at, text, state: 'open', ...(here && { only_here: true }) },
        ...(scanned ? Array.from({ length: 20 }, (_, i) => ({ id: `s${i}`, severity: 'medium', by: 'ana', at, text: `Problem ${i}.\n\nSemgrep, rule r${i}`, path: 'app/save.go', line: i + 2, state: 'open', only_here: true, tool: 'Semgrep', found: 'Found by Semgrep, imported by ana' })) : [])] },
      stages: { ready: 'ready', in_progress: ['in-progress'], in_review: ['in-review'], validation: [], closing: 'done', criteria: [], kinds: {}, guessed: false,
        steps: [{ id: 'review', kind: 'review', name: 'Review' }, { id: 'security', kind: 'security', name: 'Security' }] },
    },
    ...(here && { publish: [{ finding: 'f1', question: 'Publish this security finding?', open: true, warnings: ['This problem is not fixed yet. Publishing tells everyone.', 'It cannot be undone.'], entries: [{ by: 'ana', at, text }], shown: 'S1' }] }),
    ...(scanned && { import: { new: 20, known: 0, left_out: 3, says: ['20 new findings (20 medium), 3 left out.', 'Left out: 3 on lines this issue did not change (--all takes them).'] } }),
  });
  let here = true;
  await page.route(`**/api/issues/${id}/cycle`, (route) => route.fulfill({ json: answer(here) }));
  await page.route(`**/api/issues/${id}/cycle/import-findings`, (route) => route.fulfill({ json: answer(here, true) }));
  await page.route(`**/api/issues/${id}/cycle/publish-findings`, (route) => {
    here = false;
    return route.fulfill({ json: answer(here) });
  });
}
