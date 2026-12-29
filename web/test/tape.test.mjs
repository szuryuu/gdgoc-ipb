import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const ui = readFileSync(new URL('../js/ui.js', import.meta.url), 'utf8');
const css = readFileSync(new URL('../css/app.css', import.meta.url), 'utf8');
const login = readFileSync(new URL('../js/views/login.js', import.meta.url), 'utf8');
const queue = readFileSync(new URL('../js/views/queue.js', import.meta.url), 'utf8');
const pricing = readFileSync(new URL('../js/views/pricing.js', import.meta.url), 'utf8');
const notFound = readFileSync(new URL('../js/views/notfound.js', import.meta.url), 'utf8');

test('pita memakai satu komponen dan loop login menggandakan setengah yang sama', () => {
  assert.match(ui, /pair\.repeat\(repeats\) \+ pair\.repeat\(repeats\)/);
  assert.match(ui, /brand-tape__brand/);
  assert.match(ui, /brand-tape__line/);
  assert.match(login, /brandTape\('tape tape--dark', 6, true\)/);
  assert.match(login, /brandTape\('tape tape--light', 6, true\)/);
  assert.match(queue, /brandTape\('band__tape', 5\)/);
  assert.match(pricing, /brandTape\('pricing-band__tape', 3\)/);
  assert.match(notFound, /brandTape\('band__tape', 5\)/);
});

test('lettering pita seragam dan animasi menghormati reduced motion', () => {
  assert.match(css, /\.brand-tape__run\{[^}]*width:max-content/);
  assert.match(css, /text-transform:uppercase;letter-spacing:\.04em/);
  assert.match(css, /translateX\(-50%\)/);
  assert.match(css, /@media\(prefers-reduced-motion:reduce\)[\s\S]*\.brand-tape__run\{animation:none\}/);
});
