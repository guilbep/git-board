import { test } from 'node:test';
import assert from 'node:assert/strict';
import { agentOf, byWhom, cells, controls, criteria, criteriaHint, failed, planToDeliver, reviewLine, forgeName, held, independence, kindAt, lastReview, needsUpdate, noteStep, notOpen, onlyHere, planParts, plainHead, planPull, prLine, publishable, ranAtHead, reason, returnMoved, riskBy, riskLine, stepHref, testRule, verifyLeft } from './cycleact.ts';
import type { Cycle, GatePR } from './api/cycletypes.ts';

const stages = { ready: 'ready', in_progress: ['in-progress'], in_review: ['in-review'], validation: ['qa'], closing: 'done', criteria: ['Done when'], kinds: {}, guessed: false };
const cycle = (over: Partial<Cycle>): Cycle => ({ step: 1, at: 'intent', of: 7, name: 'Intent', stage: 'ready', done: false, gate: '', waits: { what: '', anyone: true }, mine: true, evidence: {}, stages, ...over });

test('the cells: before the step done, low risk’s Plan skipped, after it ahead', () => {
  const c = cells(cycle({ step: 4, at: 'tests', skipped: [3] }));
  assert.deepEqual(c.map((x) => `${x.n}${x.name}:${x.state}`), ['1Intent:done', '2Risk:done', '3Plan:skipped', '4Tests:current', '5Code:ahead', '6Review:ahead', '7Verify:ahead']);
  assert.ok(cells(cycle({ done: true, at: 'verify' })).every((x) => x.state === 'done'));
});

test('sign-off cells are done by their status, not their place in the list', () => {
  const st = { ...stages, validation: ['qa', 'uat'], steps: [{ id: 'code', kind: 'code', name: 'Code' }, { id: 'review', kind: 'review', name: 'Review' }, { id: 'uat', kind: 'signoff', name: 'uat', status: 'uat' }, { id: 'qa', kind: 'signoff', name: 'qa', status: 'qa' }] };
  const at = (id: string) => cells(cycle({ step: 7, at: id, of: 4, stages: st })).map((x) => `${x.id}:${x.state}`);
  assert.deepEqual(at('qa'), ['code:done', 'review:done', 'uat:ahead', 'qa:current']);
  assert.deepEqual(at('uat'), ['code:done', 'review:done', 'uat:current', 'qa:done']);
  // verify, and a key no status names, keep their place in the list
  const so = (id: string) => ({ id, kind: 'signoff', name: id, ...(id === 'verify' ? {} : { status: id }) });
  const st2 = { ...stages, validation: ['qa', 'staging'], steps: [{ id: 'review', kind: 'review', name: 'Review' }, so('qa'), so('verify'), so('typo')] };
  const at2 = (id: string) => cells(cycle({ step: 7, at: id, of: 4, stages: st2 })).map((x) => `${x.id}:${x.state}`);
  assert.deepEqual(at2('qa'), ['review:done', 'qa:current', 'verify:ahead', 'typo:ahead']);
  assert.deepEqual(at2('verify'), ['review:done', 'qa:done', 'verify:current', 'typo:ahead']);
});

test('the controls follow the actions the server offers', () => {
  assert.deepEqual(controls(cycle({ actions: ['set-risk'] })), [{ kind: 'risk' }]);
  assert.deepEqual(controls(cycle({ actions: ['start'] })), [{ kind: 'press', action: 'start', label: 'Start: move to in-progress' }]);
  assert.deepEqual(controls(cycle({ actions: ['verify', 'check', 'signoff'] })), [{ kind: 'verify' }]);
  assert.deepEqual(controls(cycle({ actions: ['to-validation'] })), [{ kind: 'press', action: 'to-validation', label: 'Move to qa' }]);
  assert.deepEqual(controls(cycle({})), []);
});

test('the criteria carry their last check', () => {
  const c = cycle({ evidence: { criteria: ['it saves', 'it loads'], checks: [{ index: 1, by: 'ann', at: '' }] } });
  assert.deepEqual(criteria(c), [{ index: 0, text: 'it saves' }, { index: 1, text: 'it loads', by: 'ann' }]);
});

test('a run at the head needs no reason to sign off; none at all does', () => {
  assert.equal(ranAtHead(cycle({ evidence: { head: 'abc', runs: [{ by: 'a', commit: 'abc', at: '' }] } })), true);
  assert.equal(ranAtHead(cycle({ evidence: { head: 'abc', runs: [{ by: 'a', commit: 'old', at: '' }] } })), false);
  assert.equal(ranAtHead(cycle({ evidence: {} })), false); // no run at all
});

test('Verify says what is left before the sign-off', () => {
  const ev = { head: 'abc', criteria: ['it saves', 'it loads'], checks: [{ index: 1, by: 'ann', at: '' }] };
  assert.deepEqual(verifyLeft(cycle({ evidence: ev })), ['record a run', 'look at 1 criterion']);
  assert.deepEqual(verifyLeft(cycle({ evidence: { ...ev, checks: [], runs: [{ by: 'a', commit: 'abc', at: '' }] } })), ['look at 2 criteria']);
  // checks declared at the merged commit: their proofs count, a pasted run does not
  const proof = (proven: boolean) => ({ proof: { checks: [{ name: 'vet', proven }] } });
  assert.deepEqual(verifyLeft({ ...cycle({ evidence: { ...ev, runs: [{ by: 'a', commit: 'abc', at: '' }] } }), ...proof(false) }), ['run the checks', 'look at 1 criterion']);
  assert.deepEqual(verifyLeft({ ...cycle({ evidence: { ...ev, checks: [{ index: 0, by: 'a', at: '' }, { index: 1, by: 'a', at: '' }] } }), ...proof(true) }), []);
});

test('a criterion proved by a test needs no look; one not proven does, with why', () => {
  const ev = {
    head: 'abc', runs: [{ by: 'a', commit: 'abc', at: '' }], criteria: ['it saves', 'it syncs', 'it reads'],
    criteria_marks: [{ proved_by: 'e2e', proven: true, verdict: 'PASSED' }, { how: 'open Settings', proved_by: 'unit', verdict: 'not run' }, {}],
  };
  assert.deepEqual(criteria(cycle({ evidence: ev })), [
    { index: 0, text: 'it saves', provedBy: 'e2e', proven: true, verdict: 'PASSED' },
    { index: 1, text: 'it syncs', how: 'open Settings', provedBy: 'unit', verdict: 'not run' },
    { index: 2, text: 'it reads' },
  ]);
  assert.deepEqual(verifyLeft(cycle({ evidence: ev })), ['look at 2 criteria']);
  assert.deepEqual(verifyLeft(cycle({ evidence: { ...ev, checks: [{ index: 1, by: 'a', at: '' }, { index: 2, by: 'a', at: '' }] } })), []);
});

test('Mark the plan delivered: at Code or Review, the plan on the issue’s branch, not delivered, not merged', () => {
  const ev = { branch: 'feat/x', plan: { path: 'p.md', ref: 'origin/feat/x', status: 'accepted' } };
  assert.equal(planToDeliver(cycle({ step: 5, evidence: ev })), true);
  assert.equal(planToDeliver(cycle({ step: 6, evidence: { ...ev, plan: { ...ev.plan, ref: 'feat/x' } } })), true);
  assert.equal(planToDeliver(cycle({ step: 5, evidence: { ...ev, plan: { ...ev.plan, status: 'delivered' } } })), false);
  assert.equal(planToDeliver(cycle({ step: 5, evidence: { ...ev, plan: { ...ev.plan, ref: 'main' } } })), false); // on the base: not the branch's to change
  assert.equal(planToDeliver(cycle({ step: 6, evidence: { ...ev, pr: { state: 'MERGED' } as GatePR } })), false);
  assert.equal(planToDeliver(cycle({ step: 7, evidence: ev })), false);
  // a draft nobody approved: delivered would read as approved
  const draft = { ...ev, plan: { ...ev.plan, status: 'draft' } };
  assert.equal(planToDeliver(cycle({ step: 5, evidence: draft })), false);
  assert.equal(planToDeliver(cycle({ step: 5, evidence: { ...draft, plan_approval: { by: 'ann', at: '' } } })), true);
});

test('a PR as its chip says it', () => {
  const pr = { number: 7, state: 'OPEN', draft: true } as GatePR;
  assert.equal(prLine(pr), '#7 open, draft');
  assert.equal(prLine({ ...pr, state: 'MERGED', draft: false }), '#7 merged');
});

test('a step shows its kind’s record: a sign-off step is Verify’s', () => {
  assert.equal(kindAt(cycle({}), 'plan'), 3);
  const st = { ...stages, steps: [{ id: 'code', kind: 'code', name: 'Code' }, { id: 'qa', kind: 'signoff', name: 'qa', status: 'qa' }] };
  assert.equal(kindAt(cycle({ stages: st }), 'qa'), 7);
  assert.equal(kindAt(cycle({ stages: st }), 'plan'), 0); // not in the list
});

test('a skipped or satisfied step says why', () => {
  const c = cycle({ step: 5, at: 'code', skipped: [3], evidence: { tests: [{ path: 'a_test.go' }, { path: 'b_test.go' }] } });
  const why = cells(c).map((x) => reason(c, x));
  assert.deepEqual(why, ['', '', 'Skipped: low risk', '2 test files on the branch', '', '', '']);
  const none = cycle({ step: 5, at: 'code', skipped: [4] });
  assert.equal(reason(none, cells(none)[3]!), 'Skipped: no tests for this kind');
  const one = cycle({ evidence: { tests: [{ path: 'a_test.go' }] } });
  assert.equal(reason(one, cells(one)[3]!), '1 test file on the branch');
});

test('what exists shows at every step: the plan before Plan, nothing yet after', () => {
  const c = cycle({ step: 2, at: 'risk', evidence: { plan: { path: 'p.md', ref: 'feat/x' } } });
  assert.equal(held(c, 3), true);
  assert.equal(held(c, 5), false);
  assert.equal(held(cycle({ evidence: { commits: [{ sha: 'a', subject: 's', added: 1, removed: 0 }] } }), 5), true);
});

test('the note links to the step it is about', () => {
  assert.equal(noteStep(cycle({ note: 'plan not approved' })), 'plan');
  assert.equal(noteStep(cycle({ note: 'risk not set' })), 'risk');
  assert.equal(noteStep(cycle({ note: 'checks not proven at 1234567: ok not run' })), 'code');
  assert.equal(noteStep(cycle({ note: 'something else' })), '');
  assert.equal(noteStep(cycle({ note: 'plan not approved', stages: { ...stages, steps: [{ id: 'code', kind: 'code', name: 'Code' }] } })), '');
});

test('step 4’s rule for the kind, in one sentence', () => {
  const k = { ...stages, kinds: { bug: 'failing-test', doc: 'none' } };
  assert.equal(testRule(cycle({ stages: k, evidence: { kind: 'bug' } })), 'A bug needs a test that fails before the fix.');
  assert.equal(testRule(cycle({ stages: k, evidence: { kind: 'doc' } })), 'A doc needs no tests: step 4 is skipped.');
  assert.match(testRule(cycle({ stages: k })), /^This issue needs the suites/);
});

test('who set the risk: the last labels event adding it', () => {
  const ann = { name: 'Ann', login: 'ann' };
  const events = [
    { kind: 'labels', author: ann, at: '1', added: ['risk:low'] },
    { kind: 'labels', author: { name: 'Bob' }, at: '2', added: ['risk:structural'], removed: ['risk:low'] },
  ];
  assert.deepEqual(riskBy(events, 'structural'), { by: 'Bob', at: '2' });
  assert.deepEqual(riskBy(events, 'low'), { by: 'ann', at: '1' });
  assert.equal(riskBy(events, 'normal'), null);
  assert.equal(riskBy(undefined, 'low'), null);
});

test('Approve the plan comes with Send back', () => {
  assert.deepEqual(controls(cycle({ actions: ['approve-plan'] })), [{ kind: 'press', action: 'approve-plan', label: 'Approve the plan' }, { kind: 'return' }]);
});

test('a sent-back plan: did the branch move since', () => {
  const ret = { by: 'bob', at: '', body: 'x', commit: 'abc' };
  assert.equal(returnMoved(cycle({ evidence: { plan_return: ret, head: 'abc' } })), false);
  assert.equal(returnMoved(cycle({ evidence: { plan_return: ret, plan_head: 'def' } })), true);
  assert.equal(returnMoved(cycle({ evidence: { plan_return: { by: 'bob', at: '', body: 'x' }, head: 'abc' } })), null);
  assert.equal(returnMoved(cycle({ evidence: {} })), null);
});

test('Update the branch: the pull request conflicts or is behind, or the base has commits the branch lacks', () => {
  const pr = { number: 7, state: 'OPEN', mergeable: 'MERGEABLE', merge_state: 'CLEAN' } as GatePR;
  const at = (p: Partial<GatePR> | null, behind = 0) => needsUpdate(cycle({ behind, evidence: { branch: 'feat/x', pr: p ? { ...pr, ...p } : null } }));
  assert.equal(at({}), false);
  assert.equal(at({ mergeable: 'CONFLICTING' }), true);
  assert.equal(at({ merge_state: 'BEHIND' }), true);
  assert.equal(at(null, 2), true);
  assert.equal(at({ state: 'MERGED' }, 2), false);
  assert.equal(needsUpdate(cycle({ behind: 2, evidence: {} })), false);
});

test('a failed check of the pull request: said with its forge, none once merged', () => {
  const pr = { number: 7, url: 'https://github.com/o/r/pull/7', state: 'OPEN', checks: [{ name: 'e2e', state: 'failure', required: false, url: 'https://github.com/o/r/actions/runs/1' }, { name: 'lint', state: 'success', required: true }] } as GatePR;
  assert.deepEqual(failed(pr).map((k) => k.name), ['e2e']);
  assert.deepEqual(failed({ ...pr, state: 'MERGED' }), []);
  assert.equal(forgeName(pr.url), 'GitHub');
  assert.equal(forgeName('https://gitlab.example.org/o/r/-/merge_requests/3'), 'GitLab');
  assert.equal(forgeName('https://git.example.org/o/r/pulls/3'), 'the forge');
});

test('the last review: who, when, at which commit, and the commits after it', () => {
  const ev = { head: 'c3', commits: [{ sha: 'c3', subject: '', added: 0, removed: 0 }, { sha: 'c2', subject: '', added: 0, removed: 0 }, { sha: 'c1', subject: '', added: 0, removed: 0 }] };
  const by = { name: 'Ann', login: 'ann' };
  const rev = (state: string, commit: string, at = '2026-12-07T10:00:00Z') => ({ kind: 'comment', author: by, at, body: 'Reads well', review: { state, commit } });
  const line = { kind: 'comment', author: by, at: '2026-12-07T12:00:00Z', body: 'here', review: { path: 'a.go', commit: 'c3' } };
  assert.equal(lastReview(cycle({ evidence: ev }), []), null);
  assert.deepEqual(lastReview(cycle({ evidence: ev }), [rev('REQUEST_CHANGES', 'c1'), rev('APPROVE', 'c2', '2026-12-07T11:00:00Z'), line]), { by: 'ann', at: '2026-12-07T11:00:00Z', state: 'APPROVE', commit: 'c2', body: 'Reads well', after: 1 });
  assert.equal(lastReview(cycle({ evidence: ev }), [rev('APPROVE', 'c3')])?.after, 0);
  assert.equal(lastReview(cycle({ evidence: ev }), [rev('APPROVE', 'gone')])?.after, null);
});

test('the headings hint: the configuration\'s names, only while the description has no criteria', () => {
  assert.equal(criteriaHint(cycle({})), 'Write the criteria in the description: a task list (- [ ] one item a line), or a list under one of these headings: Done when.');
  assert.equal(criteriaHint(cycle({ evidence: { criteria: ['it works'] } })), '');
  assert.equal(criteriaHint(cycle({ evidence: { no_criteria: true } })), '');
  assert.equal(criteriaHint(null), '');
});

test('the last review in one sentence, a space before the commits after it', () => {
  const r = { by: 'ann', at: '', state: 'APPROVE' as const, commit: 'f3ad3a2aaaa', body: '', after: 1 };
  assert.equal(reviewLine(r, 'today'), 'Approved by ann on today at f3ad3a2. 1 commit came after.');
  assert.equal(reviewLine({ ...r, after: 2, state: 'REQUEST_CHANGES' }, 'today'), 'Changes requested by ann on today at f3ad3a2. 2 commits came after.');
  assert.equal(reviewLine({ ...r, after: 0, commit: undefined } as never, 'today'), 'Approved by ann on today.');
});

test('a step has an address, and a later one says why it is not open', () => {
  assert.equal(stepHref('abc', 'plan'), '#/issues/abc?step=plan');
  const c = cycle({ step: 2, at: 'risk', name: 'Risk' });
  const [intent, risk, plan] = cells(c);
  assert.equal(notOpen(c, plan!, 'Anyone to set the risk class.'), 'Not open yet: the issue is at Risk. Anyone to set the risk class.');
  assert.equal(notOpen(c, risk!, 'x'), '');
  assert.equal(notOpen(c, intent!, 'x'), '');
});

test('each risk class says what it skips, who approves the plan and who reviews', () => {
  const c = cycle({});
  assert.equal(riskLine(c, 'low'), 'Skips the Plan step: nobody approves a plan. One review.');
  assert.equal(riskLine(c, 'normal'), 'Skips nothing. Anyone approves the plan here. One review.');
  assert.equal(riskLine(c, 'structural'), 'Skips nothing. The plan is approved on its pull request, or here when the project has one person. Needs an independent review: another person, or another agent.');
  assert.match(riskLine(cycle({ stages: { ...stages, roles: { plan: 'lead-dev' } } }), 'normal'), /The lead-dev role approves the plan here/);
  const short = { ...stages, steps: [{ id: 'risk', kind: 'risk', name: 'Risk' }, { id: 'code', kind: 'code', name: 'Code' }] };
  assert.equal(riskLine(cycle({ stages: short }), 'normal'), 'This project has no Plan step.');
});

test('the pull request that holds the plan: the plan branch’s, or the issue branch’s, with plans-in-pr', () => {
  const st = { ...stages, plans_in_pr: true };
  const pr = { number: 7 } as GatePR;
  const plan_pr = { number: 8 } as GatePR;
  const ev = { branch: 'feat/x', plan_branch: 'plan/x', pr, plan_pr };
  const at = (ref: string, s = st) => planPull(cycle({ stages: s, evidence: { ...ev, plan: { path: 'p.md', ref } } }))?.number;
  assert.equal(at('origin/feat/x'), 7);
  assert.equal(at('plan/x'), 8);
  assert.equal(at('origin/main'), undefined); // on the base: no pull request holds it
  assert.equal(at('feat/x', { ...st, plans_in_pr: false }), undefined);
  assert.equal(planPull(cycle({ stages: st, evidence: ev })), null);
});

test('the plan’s title is its first heading, shown once', () => {
  assert.deepEqual(planParts('<h1 id="a">Save &amp; <code>load</code> &amp;lt;</h1>\n<p>Text</p>'), { title: 'Save & load &lt;', html: '<p>Text</p>' });
  assert.deepEqual(planParts('<p>Text</p><h1>Later</h1>'), { title: '', html: '<p>Text</p><h1>Later</h1>' });
  assert.deepEqual(planParts(undefined), { title: '', html: '' });
});

test('an action names its agent and the person it ran for', () => {
  assert.equal(byWhom('ann'), 'ann');
  assert.equal(byWhom('ann', { role: 'qa' }), 'the qa agent, for ann');
  assert.equal(byWhom('ann', { role: 'reviewer', model: 'm2' }), 'the reviewer agent (m2), for ann');
  assert.deepEqual(agentOf({ 'agent:role': 'qa' }), { role: 'qa' });
  assert.equal(agentOf({ 'agent:model': 'm2' }), undefined);
  assert.equal(agentOf(undefined), undefined);
});

test('a review is independent when another agent, or a person, reads what an agent wrote', () => {
  const by = (...agents: ({ role: string; model?: string } | undefined)[]) =>
    cycle({ evidence: { commits: agents.map((agent, i) => ({ sha: `c${i}`, subject: 's', added: 1, removed: 0, ...(agent ? { agent } : {}) })) } });
  const review = (agent?: { role: string; model?: string }) => ({ by: 'ann', at: '', state: 'APPROVE' as const, body: '', after: 0, ...(agent ? { agent } : {}) });
  const coder = { role: 'coder', model: 'm1' };
  assert.equal(independence(by(coder, coder), review({ role: 'reviewer', model: 'm2' })), 'Independent: coder agent (m1) wrote the code.');
  assert.equal(independence(by(undefined, coder), review(coder)), 'Not independent: the same agent wrote code on this branch.');
  assert.equal(independence(by(coder), review()), 'Independent: coder agent (m1) wrote the code, a person reviewed it.');
  assert.match(independence(by(undefined), review(coder)), /do not name the agent/);
  // no agent named anywhere, or a person among the writers: nothing said
  assert.equal(independence(by(undefined), review()), '');
  assert.equal(independence(by(coder, undefined), review()), '');
  assert.equal(independence(by(), review()), '');
});

test('the findings only in this clone, counted as git board state counts them', () => {
  assert.equal(onlyHere(1), '1 security finding is only in this clone');
  assert.equal(onlyHere(0, 1), '1 note about a security finding is only in this clone');
  assert.equal(onlyHere(1, 2), '1 security finding and 2 notes about security findings are only in this clone');
  assert.equal(onlyHere(3), '3 security findings are only in this clone');
});

test('a published text shows as it is, without the bold marks of git-board’s first line alone', () => {
  assert.equal(plainHead('**Security finding, high in `a.go:4`**\n\n**Bold** <!-- x --> [a](https://b)'), 'Security finding, high in `a.go:4`\n\n**Bold** <!-- x --> [a](https://b)');
  assert.equal(plainHead('**Security finding fixed at 1a2b3c4:** The login'), 'Security finding fixed at 1a2b3c4: The login');
  assert.equal(plainHead('**A look** at it'), '**A look** at it');
});

test('Publish… is offered for the findings the server says wait, one by one or all', () => {
  const p = (finding?: string) => ({ ...(finding && { finding }), question: '', warnings: [], entries: [], shown: finding ?? 'all' });
  const c = cycle({ publish: [p('here'), p('board'), p()] });
  assert.equal(publishable(c, 'board')?.shown, 'board');
  assert.equal(publishable(c, '')?.shown, 'all');
  assert.equal(publishable(c, 'published'), undefined);
  assert.equal(publishable(cycle({}), ''), undefined);
});
