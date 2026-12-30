import assert from 'node:assert/strict';
import { test } from 'node:test';
import type { HomeRepository } from '../api/home.ts';
import { placeOf, placesOf, tilde } from './place.ts';

test('an organization by its name, its host or its page', () => {
  for (const s of ['lab-a', ' github.com/lab-a ', 'https://GitHub.com/lab-a/']) assert.equal(placeOf(s), 'github.com/lab-a');
  assert.equal(placeOf('gitlab.example.org/Lab/sub'), 'gitlab.example.org/Lab/sub');
  assert.equal(placeOf(''), '');
});

test('the organizations of the code that is here, but those added', () => {
  const at = (origin?: string) => ({ origin }) as HomeRepository;
  const repos = [at('github.com/a/x'), at('github.com/b/x'), at('github.com/b/y'), at('github.com/C/x'), at(), at('odd')];
  assert.deepEqual(placesOf(repos, ['github.com/c']), [{ place: 'github.com/b', n: 2 }, { place: 'github.com/a', n: 1 }]);
});

test('the own folder is ~', () => {
  assert.equal(tilde('/u/ann/git', '/u/ann'), '~/git');
  assert.equal(tilde('/u/anna/git', '/u/ann'), '/u/anna/git');
});
