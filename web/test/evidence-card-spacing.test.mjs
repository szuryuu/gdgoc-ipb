import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const css = readFileSync(new URL('../css/app.css', import.meta.url), 'utf8');
const view = readFileSync(new URL('../js/views/case.js', import.meta.url), 'utf8');

const rule = selector => {
  const match = css.match(new RegExp(`${selector}\\{([^}]*)\\}`));
  assert.ok(match, `missing CSS rule: ${selector}`);
  return match[1];
};

const padding = declarations => {
  const match = declarations.match(/padding:([^;]+)/);
  assert.ok(match, 'evidence card spacing must declare padding');
  return match[1].trim().split(/\s+/);
};

const variants = [
  'video pembeli + video packing',
  'foto pembeli + video packing',
  'foto pembeli + tidak ada packing',
  'tidak ada bukti pembeli + video packing',
  'packing tidak berhasil diperiksa'
];

for (const variant of variants) {
  test(`${variant} memakai padding atas dan bawah yang sama`, () => {
    const desktop = padding(rule('\\.cpage \\.pair'));
    const mobile = padding(rule('  \\.cpage \\.pair'));
    assert.equal(desktop.length, 1);
    assert.equal(mobile.length, 1);
    assert.equal(desktop[0], 'var(--space-4)');
    assert.equal(mobile[0], 'var(--space-3)');
    assert.match(rule('\\.cpage \\.shot'), /aspect-ratio:4\/3/);
    assert.match(view, /capsub capsub--empty/);
  });
}

test('kolom tanpa status tetap menyediakan slot status yang tidak terlihat', () => {
  assert.match(rule('\\.cpage \\.capsub--empty'), /visibility:hidden/);
  assert.match(rule('\\.cpage \\.capsub--empty'), /min-height:1\.5em/);
});

test('packing kosong memakai tile responsif dengan separator dan helper ringkas', () => {
  assert.match(view, /pair pair--packing-empty/);
  assert.match(view, /Belum bisa dibandingkan/);
  assert.match(view, /shot empty shot--packing-empty/);
  assert.match(view, /\$\{I\('videoOff'\)\}<b>Belum ada video packing<\/b>/);
  assert.match(view, /class="btn btn--dark" href="#\/unggah\?order=/);
  assert.match(view, /class="capsub packing-empty__helper">Tanpa ini, isi paket saat dikirim tidak bisa dibuktikan\.</);
  assert.match(view, /const meta = String\(ev\.meta \|\| ''\)/);
  assert.match(view, /'bukti \$1\/\$2'/);
  assert.match(css, /\.cpage \.shot--packing-empty\{gap:var\(--space-2\);padding:var\(--space-4\);background:var\(--bg\)\}/);
  assert.match(css, /\.cpage \.shot--packing-empty \.btn\{min-height:44px;height:44px;white-space:nowrap\}/);
  assert.match(css, /\.cpage \.pair--packing-empty \.vs::before/);
  assert.match(css, /\.cpage \.pair--packing-empty \.shot--packing-empty \.btn\{width:100%\}/);
  assert.match(css, /\.cpage figcaption \.mono\{[^}]*white-space:nowrap/);
});
