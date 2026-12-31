import assert from 'node:assert/strict';
import test from 'node:test';
import { foldersIn, kindOf, pictureIn } from './kind.ts';

test('what a repository is for: its topics, its name, then its language', () => {
  assert.equal(kindOf('atlas', { topics: ['vue', 'maplibre'], language: 'TypeScript' }), 'map');
  assert.equal(kindOf('alpine-map', { language: 'Vue' }), 'map');
  assert.equal(kindOf('stations', { topics: ['ETL'] }), 'data');
  assert.equal(kindOf('stations', { language: 'Vue' }), 'web');
  assert.equal(kindOf('mapper'), ''); // a word, not a part of one
  assert.equal(kindOf('notes', { language: 'Go' }), '');
});

test('its picture: a drawing first, and only folders that are there', () => {
  assert.equal(pictureIn(['README.md', 'favicon.ico', 'logo.svg']), 'logo.svg');
  assert.equal(pictureIn(['README.md']), undefined);
  assert.deepEqual(foldersIn(['src', 'web', 'public']), ['public', 'web']);
});
