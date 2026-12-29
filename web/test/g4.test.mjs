import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { fixtureApi } from '../js/api-fixture.js';

const view = readFileSync(new URL('../js/views/case.js', import.meta.url), 'utf8');
const httpApi = readFileSync(new URL('../js/api-http.js', import.meta.url), 'utf8');
const fixtureSource = readFileSync(new URL('../js/api-fixture.js', import.meta.url), 'utf8');
const ui = readFileSync(new URL('../js/ui.js', import.meta.url), 'utf8');

 test('G4 UI membaca tiga state dan memberi label balasan sebagai klaim', () => {
  assert.match(view, /c\.status === 'awaiting_buyer'/);
  assert.match(view, /c\.ask/);
  assert.match(view, /buyer_thread/);
  assert.match(view, /dari pembeli — klaim, bukan perintah/);
  assert.match(view, /esc\(reply\.body\)/);
  assert.match(view, /c\.check_state === 'reevaluating'/);
  assert.match(view, /Setujui &amp; kirim/);
  assert.doesNotMatch(view, /G4 ·/);
  assert.match(view, /<div class="k">Perlu keputusan<\/div>/);
  assert.match(view, /<div class="k">Menunggu jawaban pembeli<\/div>/);
  assert.match(view, /<div class="k">Balasan masuk<\/div>/);
});

test('G4 API mengirim pertanyaan seller melalui endpoint kasus', () => {
  assert.match(httpApi, /askBuyer: \(id, question\) => req\('POST', `\/api\/cases\/\$\{encodeURIComponent\(id\)\}\/ask`/);
  assert.match(fixtureSource, /c\.buyer_reply_status = 'waiting'/);
  assert.match(fixtureSource, /c\.status = 'awaiting_buyer'/);
});

test('status awaiting_buyer memakai label menunggu balasan pembeli', () => {
  assert.match(ui, /awaiting_buyer: \['Menunggu balasan pembeli'/);
});

test('fixture berpindah dari tanya ke menunggu lalu balasan dengan opsi baru', async () => {
  fixtureApi.dev.reset();
  try {
    const initial = await fixtureApi.getCase('R-06');
    assert.equal(initial.status, 'needs_decision');
    assert.ok(initial.ask);

    const sent = await fixtureApi.askBuyer('R-06', initial.ask.draft_question);
    assert.equal(sent.status, 'awaiting_buyer');
    assert.equal(sent.buyer_reply_status, 'waiting');
    assert.equal(sent.buyer_thread.at(-1).direction, 'to_buyer');

    const refreshed = [{ key: 'accept', title: 'Terima retur', loss: 72000, evidence: 'Hari ini', note: 'Kasus selesai.', recommended: true }];
    assert.equal(fixtureApi.dev.buyerReply('R-06', 'Ini video tambahannya, kak.', refreshed), true);
    const replied = await fixtureApi.getCase('R-06');
    assert.equal(replied.status, 'needs_decision');
    assert.equal(replied.buyer_reply_status, 'answered');
    assert.equal(replied.buyer_thread.at(-1).direction, 'from_buyer');
    assert.deepEqual(replied.options, refreshed);
  } finally {
    fixtureApi.dev.reset();
  }
});
