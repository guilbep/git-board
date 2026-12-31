import assert from 'node:assert/strict';
import test from 'node:test';
import { hostIn, policyOf } from './hosts.ts';

test('the host in what a person wrote', () => {
  for (const [typed, host] of [['gitlab.lab.ch', 'gitlab.lab.ch'], [' https://GitLab.lab.ch/alp/data ', 'gitlab.lab.ch'], ['gitlab.lab.ch:8443/x', 'gitlab.lab.ch:8443'], ['https://me:pw@gitlab.lab.ch', 'gitlab.lab.ch']])
    assert.equal(hostIn(typed!), host, typed);
  // nothing that could write a rule of its own
  for (const typed of ['', 'gitlab', 'http://gitlab.lab.ch', '*.lab.ch', 'a.ch;connect-src', "a.ch,'self'", 'a b.ch', 'javascript:alert(1)']) assert.equal(hostIn(typed), '', typed);
});

test('the policy names the hosts, and no other', () => {
  assert.equal(policyOf(['github.com', 'gitlab.com', 'gitlab.lab.ch']).split(';')[0], "connect-src 'self' https://api.github.com https://gitlab.com https://gitlab.lab.ch");
});
