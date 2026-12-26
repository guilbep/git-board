import { test } from 'node:test';
import assert from 'node:assert/strict';
import type { Draft, EnvState, ReleaseJob, ReleaseRow, ReleaseStep, TargetState } from './api/releases.ts';
import { errorParts, behindText, bump, checkIcon, cutHint, draftGaps, cutLabel, groupReleases, jobTitle, markClass, nextTag, older, olderFinals, plural, promotion, registryName, releaseBadge, releaseSource, artifactLines, proofText, checkText, scanText, deploymentText, installSteps, releasePath, repoName, repoNames, sha7, splitParts, splitText, stepLabel, stepState, takenOf } from './releases.ts';

function row(name: string): ReleaseRow {
  const [, major, minor, patch, label, rc] = /^v(\d+)\.(\d+)\.(\d+)(?:-([a-z][a-z0-9]*)\.(\d+))?$/.exec(name)!;
  const version = { major: +major!, minor: +minor!, patch: +patch!, rc: +(rc ?? 0), ...(label && label !== 'rc' ? { pre: label } : {}) };
  return {
    tag: { name, commit: 'c-' + name, message: '', date: '2026-10-01T10:00:00Z', version },
    names: [name],
    record: null,
    runsIn: [],
    beforeGitBoard: false,
  };
}

function target(name: string, version: string, commit = 'c-' + version): TargetState {
  return { name, repo: name, path: 'overlays/prod', deployed: { commit, version, images: {}, chart: '' }, since: null };
}

function env(e: Partial<EnvState>): EnvState {
  return { name: 'prod', role: 'last', targets: [], commit: '', version: '', split: false, adopted: true, behind: [], ...e };
}

test('groupReleases puts candidates under their version', () => {
  const g = groupReleases([row('v1.4.20-rc.2'), row('v1.4.20-rc.1'), row('v1.4.19')]);
  assert.deepEqual(g.map((x) => x.version), ['1.4.20', '1.4.19']);
  assert.equal(g[0]!.final, undefined);
  assert.deepEqual(g[0]!.candidates.map((c) => c.tag.name), ['v1.4.20-rc.2', 'v1.4.20-rc.1']);
  assert.equal(g[1]!.final?.tag.name, 'v1.4.19');
  assert.deepEqual(g[1]!.candidates, []);
});

test('behindText', () => {
  assert.equal(behindText(env({ name: 'dev', behind: ['a', 'b'] })), 'Runs 2 merges behind the dev branch');
  assert.equal(behindText(env({ name: 'dev', behind: ['a'] })), 'Runs 1 merge behind the dev branch');
  // the trunk as the server names it, when it isn't the environment's name
  assert.equal(behindText(env({ name: 'dev', behind: ['a'] }), 'main'), 'Runs 1 merge behind the main branch');
});

test('splitText names each target', () => {
  const split = env({ split: true, targets: [target('enack8s', 'v1.4.20'), target('openshift', 'v1.4.19')] });
  assert.equal(splitText(split), 'prod runs two releases. enack8s is on v1.4.20, openshift still on v1.4.19.');
  // the highest version leads, whatever the config's order: deploys only
  // move forward, so the lagging target is behind even when edited last
  const moved = (t: TargetState, date: string): TargetState => ({ ...t, since: { commit: 'x', author: 'a', version: t.deployed.version, date } });
  const reversed = env({ split: true, targets: [moved(target('openshift', 'v1.4.19'), '2026-10-17T16:02:00+02:00'), moved(target('enack8s', 'v1.4.20'), '2026-09-28T10:00:00Z')] });
  assert.equal(splitText(reversed), 'prod runs two releases. enack8s is on v1.4.20, openshift still on v1.4.19.');
  assert.deepEqual(splitParts(reversed), ['prod runs two releases.', 'enack8s is on v1.4.20, openshift still on v1.4.19.']);
  // a final is past its candidates
  const final = env({ split: true, targets: [target('enack8s', 'v1.4.20-rc.2'), target('openshift', 'v1.4.20')] });
  assert.equal(splitText(final), 'prod runs two releases. openshift is on v1.4.20, enack8s still on v1.4.20-rc.2.');
  // an overlay not adopted has no version: its commit, else none
  const unadopted = env({ split: true, targets: [target('enack8s', 'v1.4.20'), target('openshift', '', '')] });
  assert.equal(splitText(unadopted), 'prod runs two releases. enack8s is on v1.4.20, openshift still on no known commit.');
});

test('stepState', () => {
  const step = (name: string, state: 'running' | 'done' | 'failed') => ({ name, detail: '', state });
  const running: ReleaseJob = { kind: 'deploy', subject: 'dev', state: 'running', steps: [step('frontend', 'done'), step('backend', 'running')], started_at: '' };
  assert.equal(stepState(running, 0), 'done');
  assert.equal(stepState(running, 1), 'now');
  assert.equal(stepState(running, 2), 'todo');
  assert.equal(stepState(undefined, 0), 'todo');
  const failed: ReleaseJob = { ...running, state: 'failed', error: 'boom', steps: [step('frontend', 'done'), step('backend', 'failed')] };
  assert.equal(stepState(failed, 0), 'done');
  assert.equal(stepState(failed, 1), 'failed');
  // failed outside a step: its last step still carries the failure
  const after: ReleaseJob = { ...running, state: 'failed', error: 'push refused', steps: [step('frontend', 'done'), step('backend', 'done')] };
  assert.equal(stepState(after, 1), 'failed');
});

test('promotion: a candidate in the environment before last', () => {
  const envs = [env({ name: 'dev', role: 'follow', version: '1.4.20-dev.7.g8c41d2e' }), env({ name: 'stage', role: 'candidate', version: 'v1.4.20-rc.2' }), env({ name: 'prod', role: 'last', version: 'v1.4.19' })];
  assert.deepEqual(promotion(envs, 1), { tag: 'v1.4.20-rc.2', final: 'v1.4.20', to: 'prod' });
  assert.equal(promotion(envs, 0), null);
  assert.equal(promotion(envs, 2), null);
  assert.equal(promotion([envs[0]!, { ...envs[1]!, version: 'v1.4.20' }, envs[2]!], 1), null);
  assert.equal(promotion([envs[0]!, { ...envs[1]!, split: true }, envs[2]!], 1), null);
  assert.equal(promotion([envs[0]!, envs[1]!, { ...envs[2]!, version: 'v1.4.20' }], 1), null);
});

test('jobTitle', () => {
  const job: ReleaseJob = { kind: 'rollback', subject: 'prod to v1.4.19', state: 'running', steps: [], started_at: '' };
  assert.equal(jobTitle(job), 'Rolling back prod to v1.4.19');
  assert.equal(jobTitle({ ...job, state: 'done' }), 'Rolled back prod to v1.4.19');
  assert.equal(jobTitle({ ...job, kind: 'cut', subject: '', state: 'failed' }), 'The cut of a release stopped');
});

test('stepLabel says what each step did', () => {
  const s = (name: string, detail = '', state: ReleaseStep['state'] = 'done'): ReleaseStep => ({ name, detail, state });
  const names = { 'git@github.com:EPFL-ENAC/enack8s-app-config.git': 'enack8s' };
  assert.equal(stepLabel(s('frontend', 'built sha256:aa'), names), 'Image frontend built and pushed');
  assert.equal(stepLabel(s('backend', 'reused sha256:bb'), names), 'Image backend ready');
  assert.equal(stepLabel(s('backend', '', 'running'), names), 'Image backend');
  assert.equal(stepLabel(s('chart', 'pushed v1.4.20 sha256:cc'), names), 'Chart packaged');
  assert.equal(stepLabel(s('scan', 'frontend 0 critical, 0 high'), names), 'Images scanned (frontend 0 critical, 0 high)');
  assert.equal(stepLabel(s('chart', 'helm: no Chart.yaml', 'failed'), names), 'Chart');
  assert.equal(stepLabel(s('tag', 'pushed v1.4.20-rc.3'), names), 'Tag v1.4.20-rc.3 pushed');
  assert.equal(stepLabel(s('record', 'created abc1234'), names), 'Release record written');
  assert.equal(stepLabel(s('dev on git@github.com:EPFL-ENAC/enack8s-app-config.git', 'pushed 1a2b3c4'), names), 'Pointing dev at it (enack8s)');
  assert.equal(stepLabel(s('dev on /tmp/other.git', '', 'running'), names), 'Pointing dev at it (/tmp/other.git)');
  assert.equal(stepLabel(s('a step this page doesn’t know'), names), 'a step this page doesn’t know');
});

test('cutLabel says the tag, and where it goes when it deploys', () => {
  const d = { tag: 'v1.4.20-rc.3' } as Draft;
  assert.equal(cutLabel(d, true, 'stage'), 'Cut v1.4.20-rc.3 and deploy to stage');
  assert.equal(cutLabel(d, false, 'stage'), 'Cut v1.4.20-rc.3');
});

test('checkIcon: held, failed, or left to the action', () => {
  assert.deepEqual(checkIcon(true), { name: 'check', cls: 'gb-state-ok' });
  assert.deepEqual(checkIcon(false), { name: 'error', cls: 'gb-state-warn' });
  assert.deepEqual(checkIcon(undefined), { name: 'info', cls: '' });
});

test('nextTag: the final, or the next candidate past the taken ones', () => {
  const rows = [row('v1.4.20-rc.2'), row('v1.4.20-rc.1'), row('v1.4.19'), row('v1.4.19-rc.4')];
  assert.equal(nextTag('1.4.20', false, rows), 'v1.4.20-rc.3');
  assert.equal(nextTag('v1.4.20', true, rows), 'v1.4.20');
  assert.equal(nextTag('1.5.0', false, rows), 'v1.5.0-rc.1');
  assert.equal(nextTag('1.4', false, rows), '');
  assert.equal(nextTag('1.4.20-rc.1', false, rows), '');
  // another label is listed, never counted as an rc
  assert.equal(nextTag('1.4.20', false, [...rows, row('v1.4.20-sync.8')]), 'v1.4.20-rc.3');
});

test('takenOf: what of a version is cut already', () => {
  const rows = [row('v1.4.20-rc.2'), row('v1.4.20-rc.1'), row('v1.4.19'), row('v1.4.19-rc.1')];
  assert.deepEqual(takenOf('1.4.20', false, rows), ['rc.1', 'rc.2']);
  assert.deepEqual(takenOf('1.4.21', false, rows), []);
  // a final taken is the final itself
  assert.deepEqual(takenOf('1.4.19', true, rows), ['v1.4.19']);
  assert.deepEqual(takenOf('v1.4.20', true, rows), []);
  assert.deepEqual(takenOf('1.4.20', false, [row('v1.4.20-sync.8'), ...rows]), ['rc.1', 'rc.2']);
});

test('older: a final after its pre-releases, labels by byte order', () => {
  const order = ['v1.4.19', 'v1.4.20-beta.3', 'v1.4.20-rc.1', 'v1.4.20-rc.2', 'v1.4.20-sync.1', 'v1.4.20-sync.8', 'v1.4.20'].map((n) => row(n).tag.version);
  for (let i = 0; i + 1 < order.length; i++) {
    assert.ok(older(order[i]!, order[i + 1]!), `${i} older than ${i + 1}`);
    assert.ok(!older(order[i + 1]!, order[i]!), `${i + 1} not older than ${i}`);
  }
});

test('draftGaps: the issues still open, and the merges that name none', () => {
  const d = { issues: [{ number: '#1', title: 'a', kind: '', merge: 'm', open: true }, { number: '#2', title: 'b', kind: '', merge: 'm', open: false }],
    nameless: [{ commit: '0123456789', subject: 'Merge x', title: 'A title' }, { commit: 'abcdef0123', subject: 'Merge y' }] } as unknown as Draft;
  assert.deepEqual(draftGaps(d), [
    { says: '1 issue still open:', items: ['#1 a'] },
    { says: '2 merges name no issue, so the notes leave them out:', items: ['0123456 A title', 'abcdef0 Merge y'] },
  ]);
  const more = { issues: [], nameless: [], direct: 2,
    unlabelled: [{ number: '#3', title: 'c', text: 'ask first', merge: '0123456789' }, { number: '', title: '', text: 'of none', merge: 'abcdef0123' }],
    reverted: [{ number: '#4', title: 'd', kind: '', merge: '0123456789' }] } as unknown as Draft;
  assert.deepEqual(draftGaps(more), [
    { says: 'Breaking, but its issue has no `breaking` label, so the version does not count it:', items: ['0123456 #3 c: ask first', 'abcdef0 of none'] },
    { says: 'Reverted since, so not in the notes:', items: ['0123456 #4 d'] },
    { says: '2 commits made on the trunk without a merge (a squash, say) are not read: look at them, and add to the notes what they miss.', items: [] },
  ]);
  assert.deepEqual(draftGaps({ ...d, issues: [], nameless: [], direct: 0 }), []);
});

test('cutHint: the proposal, then the tag and what is taken', () => {
  const v = (s: string) => row(s).tag;
  const issue = (kind: string) => ({ number: '#1', title: 't', kind, merge: 'm' });
  const d = { previous: v('v1.4.19'), proposed: { major: 1, minor: 4, patch: 20, rc: 0 }, issues: [1, 2, 3, 4, 5].map(() => issue('fix')) } as Draft;
  assert.deepEqual(cutHint(d, 'v1.4.20-rc.3', ['rc.1', 'rc.2'], false), ['Proposed: a patch, because none of the 5 issues is a feat. The tag will be', 'v1.4.20-rc.3', ': rc.1 and rc.2 are taken.']);
  assert.deepEqual(cutHint({ ...d, issues: [issue('fix')] }, 'v1.4.20-rc.1', [], false), ['Proposed: a patch, because its one issue isn’t a feat. The tag will be', 'v1.4.20-rc.1', '.']);
  assert.equal(cutHint({ ...d, issues: [] }, 'v1.4.20', [], true)[0], 'Proposed: a patch, since no merge names an issue. The tag will be');
  assert.equal(cutHint({ ...d, proposed: { major: 1, minor: 5, patch: 0, rc: 0 } }, 'v1.5.0-rc.1', [], false)[0], 'Proposed: a minor, because one of the issues is a feat. The tag will be');
  assert.equal(cutHint({ ...d, proposed: { major: 2, minor: 0, patch: 0, rc: 0 } }, 'v2.0.0-rc.1', ['rc.1'], false)[2], ': rc.1 is taken.');
  assert.equal(cutHint({ ...d, proposed: { major: 2, minor: 0, patch: 0, rc: 0 } }, 'v2.0.0-rc.1', [], false)[0], 'Proposed: a major, because an issue is labelled breaking. The tag will be');
  assert.equal(cutHint({ ...d, previous: null, proposed: { major: 0, minor: 1, patch: 0, rc: 0 } }, 'v0.1.0', [], true)[0], 'Proposed: 0.1.0, the first release. The tag will be');
  // a final cut already, a version that isn't one
  assert.deepEqual(cutHint(d, 'v1.4.19', ['v1.4.19'], true), ['Proposed: a patch, because none of the 5 issues is a feat. The tag', 'v1.4.19', ' is cut already: choose another version.']);
  assert.deepEqual(cutHint(d, '', [], false), ['Proposed: a patch, because none of the 5 issues is a feat. A version is three numbers, like 1.4.20.', '', '']);
});

test('releaseBadge says what it is and where it runs', () => {
  const r = (name: string, runsIn: string[], yanked = '') => ({ ...row(name), runsIn, record: yanked ? ({ yanked } as ReleaseRow['record']) : null });
  assert.deepEqual(releaseBadge(r('v1.4.20-rc.2', ['stage'])), { text: 'Candidate · in stage', cls: 'epfl-badge-tertiary' });
  assert.deepEqual(releaseBadge(r('v1.4.20', ['stage', 'prod'])), { text: 'Release · in stage and prod', cls: 'epfl-badge-dark' });
  assert.deepEqual(releaseBadge(r('v1.4.20-rc.1', [])), { text: 'Candidate', cls: 'epfl-badge-tertiary' });
  assert.deepEqual(releaseBadge(r('v1.4.20-rc.1', ['stage'], 'broken')), { text: 'Yanked', cls: 'gb-rel-badge-yanked' });
  assert.deepEqual(releaseBadge(r('v1.4.20-sync.8', ['dev'])), { text: 'Pre-release · in dev', cls: 'epfl-badge-tertiary' });
});

test('the small helpers', () => {
  assert.equal(sha7('8c41d2e0a1b2'), '8c41d2e');
  assert.equal(plural(1, 'issue'), '1 issue');
  assert.equal(plural(4, 'issue'), '4 issues');
  assert.equal(releasePath('v1.4.20-rc.2'), '/releases/v1.4.20-rc.2');
  assert.deepEqual(markClass('dev'), ['gb-envmark', '']);
  assert.deepEqual(markClass('prod'), ['gb-envmark', 'gb-envmark-prod']);
  assert.deepEqual(repoNames([env({ targets: [target('enack8s', 'v1'), target('openshift', 'v1')] })]), { enack8s: 'enack8s', openshift: 'openshift' });
});

test('olderFinals: the finals before what the environment runs, not yanked', () => {
  const yanked = { ...row('v1.4.18'), record: { yanked: 'broken' } as ReleaseRow['record'] };
  const rows = [row('v1.4.21-rc.1'), row('v1.4.20'), row('v1.4.20-rc.2'), row('v1.4.19'), yanked, row('v1.4.17')];
  const prod = env({ version: 'v1.4.20', targets: [target('enack8s', 'v1.4.20')] });
  assert.deepEqual(olderFinals(prod, rows).map((r) => r.tag.name), ['v1.4.19', 'v1.4.17']);
  // split: older than the target ahead
  const split = env({ split: true, version: '', targets: [target('enack8s', 'v1.4.19'), target('openshift', 'v1.4.20')] });
  assert.deepEqual(olderFinals(split, rows).map((r) => r.tag.name), ['v1.4.19', 'v1.4.17']);
  // not a release tag: every final but none
  const dev = env({ version: '1.4.21-dev.3.gabc1234', targets: [target('enack8s', '1.4.21-dev.3.gabc1234')] });
  assert.deepEqual(olderFinals(dev, rows).map((r) => r.tag.name), ['v1.4.20', 'v1.4.19', 'v1.4.17']);
});

test('older: SemVer order, a final after its candidates, equal not older', () => {
  const v = (s: string) => row(s).tag.version;
  assert.equal(older(v('v1.4.19'), v('v1.4.20')), true);
  assert.equal(older(v('v1.4.20-rc.2'), v('v1.4.20')), true);
  assert.equal(older(v('v1.4.20-rc.1'), v('v1.4.20-rc.2')), true);
  assert.equal(older(v('v1.4.20'), v('v1.4.20-rc.2')), false);
  assert.equal(older(v('v1.4.20'), v('v1.4.20')), false);
  assert.equal(older(v('v1.4.20-rc.2'), v('v1.4.20-rc.2')), false);
});

test('bump: what a version is to the final before it', () => {
  const v = (s: string) => row(s).tag.version;
  assert.equal(bump(v('v1.4.19'), v('v1.4.20-rc.2')), 'patch');
  assert.equal(bump(v('v1.4.19'), v('v1.5.0')), 'minor');
  assert.equal(bump(v('v1.4.19'), v('v2.0.0')), 'major');
  assert.equal(bump(undefined, v('v0.1.0')), '');
});

test('registryName and repoName say them short', () => {
  assert.equal(registryName('ghcr.io/epfl-enac/co2-calculator'), 'ghcr');
  assert.equal(registryName('quay.test/app'), 'quay');
  assert.equal(registryName('localhost:5000/app'), 'localhost:5000');
  assert.equal(repoName('git@github.com:EPFL-ENAC/enack8s-app-config.git'), 'enack8s-app-config');
  assert.equal(repoName('https://github.com/EPFL-ENAC/co2-calculator/'), 'co2-calculator');
});

test('stepLabel names the build and publish steps', () => {
  assert.equal(stepLabel({ name: 'build', detail: '5 archives for linux/amd64', state: 'done' }), 'Archives built (5 archives for linux/amd64)');
  assert.equal(stepLabel({ name: 'build', detail: '', state: 'running' }), 'Archives');
  assert.equal(stepLabel({ name: 'publish', detail: '', state: 'running' }), 'GitHub release');
  assert.equal(stepLabel({ name: 'publish', detail: 'v1.0.0 on GitHub, 6 files', state: 'done' }), 'Published on GitHub');
});

test('releaseSource says how a tag came to exist', () => {
  const rec = (named: NonNullable<ReleaseRow['record']>['named'], published: NonNullable<ReleaseRow['record']>['published'] = null) =>
    ({ author: 'Alice', named, published }) as ReleaseRow['record'];
  const at = (r: ReleaseRow['record'], name = 'v1.0.0') => ({ ...row(name), record: r });
  // no record, or none named: as before
  assert.deepEqual(releaseSource(row('v1.0.0')), { source: '', text: '' });
  assert.deepEqual(releaseSource({ ...row('v1.0.0'), beforeGitBoard: true }), { source: '', text: 'before git-board' });
  assert.deepEqual(releaseSource(at(rec(null))), { source: '', text: 'Alice' });
  // a cut wins over the forge's release it published
  const forge = { tag: 'v1.0.0', source: 'forge' as const, forge: 'github.com/o/r', url: 'https://github.com/o/r/releases/tag/v1.0.0', author: 'bob' };
  assert.deepEqual(releaseSource(at(rec([forge, { tag: 'v1.0.0', source: 'cut' }]))), { source: 'cut', text: 'Alice' });
  assert.deepEqual(releaseSource(at(rec([{ tag: 'v1.0.0', source: 'tag' }, forge]))), { source: 'forge', text: 'bob on github.com', url: forge.url });
  assert.deepEqual(releaseSource(at(rec([{ tag: 'v1.0.0', source: 'tag' }]))), { source: 'tag', text: 'tag only' });
  // another tag's line on the same commit doesn't count
  assert.deepEqual(releaseSource(at(rec([{ tag: 'v1.0.0-rc.1', source: 'cut' }]))), { source: '', text: 'Alice' });
  // what the project expects and the record lacks is said, with the fix
  assert.equal(releaseSource({ ...at(rec([forge])), missing: ['the archives'] }).warn,
    'Made on the forge: this project expects the archives, and the record has none. Finish makes them.');
  assert.match(releaseSource({ ...row('v1.0.0'), missing: ['the chart'] }).warn ?? '', /^Incomplete: this project expects the chart/);
  assert.equal(releaseSource({ ...at(rec([forge])), missing: [] }).warn, undefined);
});

test('artifactLines groups by artifact and place, and keeps two digests apart', () => {
  const lines = artifactLines([
    { type: 'archive', name: 'a.tar.gz', digest: 'sha256:aa', place: 'forge', built: true },
    { type: 'archive', name: 'a.tar.gz', place: 'forge' },
    { type: 'archive', name: 'a.tar.gz', digest: 'sha256:bb', place: 'forge' },
    { type: 'archive', name: 'a.tar.gz', digest: 'sha256:aa', place: 's3', url: 'https://cdn/a.tar.gz', built: true },
    { type: 'archive', name: 'b.tar.gz', place: 'forge' },
  ]);
  assert.deepEqual(lines.map((l) => [l.name, l.place, l.digests, l.built, l.unread, l.url]), [
    ['a.tar.gz', 'forge', ['sha256:aa', 'sha256:bb'], true, false, ''],
    ['a.tar.gz', 's3', ['sha256:aa'], true, false, 'https://cdn/a.tar.gz'],
    ['b.tar.gz', 'forge', [], false, true, ''],
  ]);
  assert.deepEqual(artifactLines(null), []);
});

test('proofText: recorded, signed by a known signer, rebuilt by two who built one digest', () => {
  const p = { type: 'archive', name: 'a.tar.gz', digest: 'sha256:aa', place: 'forge' };
  const sig = (signer: string, built: boolean) => ({ by: 'id', sig: 's', built, ...(signer ? { signer } : {}) });
  const text = (...sigs: ReturnType<typeof sig>[]) => proofText(artifactLines([{ ...p, sigs }]));
  assert.equal(proofText(artifactLines([p])), 'Recorded');
  assert.equal(text(sig('', true)), 'Recorded'); // a signature that didn't verify
  assert.equal(text(sig('alice', true)), 'Signed by alice');
  assert.equal(text(sig('alice', true), sig('alice', true)), 'Signed by alice'); // one signer twice is one party
  assert.equal(text(sig('alice', true), sig('ci', false)), 'Signed by alice and ci'); // ci read it, and didn't build it
  assert.equal(text(sig('alice', true), sig('ci', true)), 'Rebuilt: alice and ci signed, and two of them built the same digest');
  // two builds of two digests are no rebuild
  const two = artifactLines([{ ...p, sigs: [sig('alice', true)] }, { ...p, digest: 'sha256:bb', sigs: [sig('ci', true)] }]);
  assert.equal(proofText(two), 'Signed by alice and ci');
});

test('checkText: not run, passed or failed, with its signer', () => {
  assert.equal(checkText({ name: 'ci', proven: false }), 'No signed result in this clone');
  assert.equal(checkText({ name: 'ci', proven: true, verdict: 'PASSED', signer: 'alice' }), 'Passed, signed by alice');
  assert.equal(checkText({ name: 'ci', proven: false, verdict: 'FAILED', signer: 'ci' }), 'Failed, signed by ci');
});

test('scanText: the counts with a fix, a warning at a critical or a high, or no scan', () => {
  const at = Date.UTC(2026, 11, 4) / 1000;
  const scans = [
    { image: 'frontend', digest: 'sha256:aa', tool: 'trivy', counts: { CRITICAL: 0, HIGH: 0, MEDIUM: 3, LOW: 12 }, at },
    { image: 'backend', digest: 'sha256:bb', tool: 'trivy', counts: { HIGH: 1 }, at },
  ];
  assert.deepEqual(scanText(scans, 'frontend', 'sha256:aa'), { text: 'Scan (trivy, 2026-12-04): 0 critical, 0 high, 3 medium, 12 low with a fix', warn: false });
  assert.equal(scanText(scans, 'backend', 'sha256:bb').warn, true);
  assert.deepEqual(scanText(scans, 'frontend', 'sha256:cc'), { text: 'No scan recorded', warn: false }); // another digest
  assert.deepEqual(scanText(null, 'frontend', 'sha256:aa'), { text: 'No scan recorded', warn: false });
});

test('deploymentText: what Argo CD says of an overlay', () => {
  const d = { env: 'prod', target: 'k8s', app: 'app-prod', sync: 'Synced', health: 'Healthy', behind: false } as const;
  assert.equal(deploymentText(undefined), null);
  assert.deepEqual(deploymentText(d), { text: 'Argo CD (app-prod): synced, healthy', ok: true });
  assert.deepEqual(deploymentText({ ...d, sync: 'OutOfSync', health: 'Degraded' }), { text: 'Argo CD (app-prod): out of sync, degraded', ok: false });
  assert.deepEqual(deploymentText({ ...d, behind: true }), { text: 'Argo CD (app-prod): has not seen the last deploy yet', ok: false });
  assert.deepEqual(deploymentText({ ...d, app: '', sync: '', health: '' }), { text: 'Argo CD: no application reads this overlay', ok: false });
});

test('installSteps writes a command for each kind it knows', () => {
  const steps = installSteps(artifactLines([
    { type: 'image', name: 'frontend', digest: 'sha256:aa', place: 'ghcr.io/o' },
    { type: 'npm', name: '@epfl/x', version: '1.2.0', place: 'registry.npmjs.org' },
    { type: 'pypi', name: 'lmc', version: '0.3.1', place: 'pypi.org' },
    { type: 'archive', name: 'a.tar.gz', digest: 'sha256:cc', place: 's3', url: 'https://cdn/a.tar.gz' },
    { type: 'archive', name: 'b.tar.gz', place: 'forge' }, // no address: left out
    { type: 'chart', name: 'chart', place: 'chart' }, // no command known: left out
  ]));
  assert.deepEqual(steps, [
    { title: 'Pull the frontend image', code: 'docker pull ghcr.io/o/frontend@sha256:aa' },
    { title: 'Install @epfl/x', code: 'npm install @epfl/x@1.2.0' },
    { title: 'Install lmc', code: 'pip install lmc==0.3.1' },
    { title: 'Download a.tar.gz', url: 'https://cdn/a.tar.gz', code: 'sha256sum a.tar.gz  # cc' },
  ]);
});

test('errorParts: a build log gives its reason, a hint for a refused push, and the log', () => {
  const log = [
    'backend: docker buildx build --push -t ghcr.io/acme/app/backend:scan-1 /tmp/x: exit status 1: #0 building with "desktop-linux"',
    '#1 [internal] load build definition from Dockerfile',
    '#22 ERROR: failed to push ghcr.io/acme/app/backend:scan-1: failed to authorize: failed to fetch anonymous token: 403 Forbidden',
    '------',
    'ERROR: failed to build: failed to solve: failed to fetch anonymous token: unexpected status from GET request to https://ghcr.io/token?scope=x: 403 Forbidden',
    'View build details: docker-desktop://dashboard/build/x',
  ].join('\n');
  const p = errorParts(log);
  assert.equal(p.reason, 'backend: failed to build: failed to solve: failed to fetch anonymous token: unexpected status from GET request to https://ghcr.io/token?scope=x: 403 Forbidden');
  assert.match(p.hint, /Settings › Sync/);
  assert.equal(p.log, log);
  const step = errorParts(["frontend: docker buildx build /tmp/x: exit status 1: #0 building", "#17 1.394 Error: ENOENT: no such file or directory, open '/app/public/data/x.csv'", '#17 1.394     at readFileSync (node:fs:539:20)', 'ERROR: failed to build: failed to solve: process "/bin/sh -c npm run build" did not complete successfully: exit code: 1'].join('\n'));
  assert.equal(step.reason, 'frontend: failed to build: failed to solve: process "/bin/sh -c npm run build" did not complete successfully: exit code: 1. Error: ENOENT: no such file or directory, open \'/app/public/data/x.csv\'');
  assert.deepEqual(errorParts('v1.2.0 is older than what prod runs'), { reason: 'v1.2.0 is older than what prod runs', hint: '', log: '' });
});
