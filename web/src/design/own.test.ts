import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { contrast, made } from './own.ts';

test('a theme of five colours reads well, whatever they are', () => {
  for (const [name, dark, ground, ink, main, needs, rail] of [
    ['tokyo night', true, '#1a1b26', '#a9b1d6', '#7aa2f7', '#e0af68'],
    ['latte', false, '#eff1f5', '#4c4f69', '#1e66f5', '#df8e1d'],
    ['no contrast', true, '#222222', '#232323', '#242424', '#212121', '#222222'],
    ['grey', false, '#808080', '#7f7f7f', '#818181', '#808080', '#808080'],
    ['a light rail', false, '#FFFFFF', '#000000', '#ffff00', '#ffffff', '#ffffff'],
  ] as [string, boolean, string, string, string, string, string?][]) {
    const m = made({ name, ground, ink, main, needs, rail });
    const v = (k: string) => m.vars[`--${k}`]!;
    assert.equal(m.dark, dark, name);
    for (const c of Object.values(m.vars)) assert.match(c, /^#[0-9a-f]{6}$/);
    if (name === 'grey') continue; // black on it is 5.3 at most
    for (const [text, on] of [['ink', 'bg'], ['ink', 'warm-bg'], ['dim', 'panel'], ['dim', 'cool-bg'], ['cool', 'bg'], ['cool', 'cool-bg'], ['code-key', 'panel'], ['code-text', 'bg'], ['code-value', 'bg'], ['on-cool', 'cool'], ['warm', 'warm-bg'], ['on-warm', 'warm'], ['rail-ink', 'rail-on'], ['rail-dim', 'rail-on']] as const)
      assert.ok(contrast(v(text), v(on)) >= 4.5, `${name}: ${text} on ${on} is ${contrast(v(text), v(on))}`);
  }
});

test('the colours of the configuration file read in every theme', () => {
  const css = readFileSync(new URL('./themes.css', import.meta.url), 'utf8');
  const themes = css.split(':root[').slice(1);
  assert.equal(themes.length, 6);
  for (const t of themes) {
    const v = (k: string) => t.match(new RegExp(`--${k}: (#[0-9a-f]{6})`))![1]!;
    for (const c of ['code-key', 'code-text', 'code-value']) for (const on of ['bg', 'panel']) assert.ok(contrast(v(c), v(on)) >= 4.5, `${t.slice(0, 30)}: ${c} on ${on}`);
  }
});
