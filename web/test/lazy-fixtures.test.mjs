import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const read = name => readFileSync(new URL(`../js/${name}`, import.meta.url), 'utf8');

test('data contoh dan daftar kondisi hanya dimuat di mode fixture (import dinamis)', () => {
  const api = read('api.js');
  const main = read('main.js');
  assert.doesNotMatch(api, /^import .*api-fixture/m);
  assert.match(api, /await import\('\.\/api-fixture\.js'\)/);
  assert.doesNotMatch(main, /^import .*views\/conditions/m);
  assert.match(main, /api\.mode === 'fixture' \? await import\('\.\/views\/conditions\.js'\)/);
});
