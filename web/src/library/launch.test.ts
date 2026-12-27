import assert from 'node:assert/strict';
import { test } from 'node:test';
import { fits, type Thing } from './launch.ts';

const thing = (name: string, also = '', asked?: true): Thing => ({ id: name + also, name, also, says: '', icon: 'files', go: () => {}, ...(asked && { asked }) });
const names = (typed: string, all: Thing[], most?: number) => fits(all, typed, most).map((t) => t.name);

test('the best fit is first: the name, its start, a word of it, a part, then the rest', () => {
  const all = [thing('bluemaps'), thing('notes', 'lab/maps python'), thing('heat-maps'), thing('mapserver'), thing('maps'), thing('book')];
  assert.deepEqual(names('MAPS', all), ['maps', 'mapserver', 'heat-maps', 'bluemaps', 'notes']);
  assert.deepEqual(names('map', all), ['mapserver', 'maps', 'heat-maps', 'bluemaps', 'notes']);
  assert.deepEqual(names('maps python', all), ['notes']);
  assert.deepEqual(names('nothing', all), []);
});

test('without a word it has the first ones, and no theme', () => {
  const all = [thing('Theme: Fir', '', true), thing('a'), thing('b'), thing('c')];
  assert.deepEqual(names(' ', all, 2), ['a', 'b']);
  assert.deepEqual(names('fir', all), ['Theme: Fir']);
});
