import assert from 'node:assert/strict';
import { test } from 'node:test';
import { searchHref, viewOf, within } from './address.ts';

test('an address says the view, and gives back what it was made of', () => {
  assert.deepEqual(viewOf(`#/issue/${encodeURIComponent('lab a/maps#12')}`), { view: 'issue', name: 'lab a/maps#12', query: '' });
  for (const filter of ['', 'is:open scale', `${within('lab a')} 50% a/b?c#d`]) assert.deepEqual(viewOf(searchHref(filter)), { view: 'issues', name: filter, query: '' });
  assert.equal(viewOf('#/issues/100%').name, '100%');
  assert.equal(viewOf('#/issue/').view, 'issues');
  assert.deepEqual(viewOf('#/?q=a'), { view: 'library', name: '', query: 'q=a' });
  assert.deepEqual(viewOf('#/code=abc?x'), { view: 'library', name: '', query: '' });
  assert.equal(viewOf('#/today').view, 'today');
  assert.equal(within('lab/maps'), 'repo:lab/maps');
});
