import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { patchCheckProgress, patchEvidenceStatuses } from '../js/check-progress.js';

class FakeDocument {
  createElement(tag) { return new FakeElement(tag, this); }
}

class FakeElement {
  constructor(tag = 'div', ownerDocument = new FakeDocument()) {
    this.tagName = tag.toUpperCase();
    this.ownerDocument = ownerDocument;
    this.children = [];
    this.parentNode = null;
    this.attributes = {};
    this.dataset = {};
    this.className = '';
    this.textContent = '';
    this.classList = { add: name => { this.className = `${this.className} ${name}`.trim(); } };
  }
  append(child) { child.parentNode = this; this.children.push(child); }
  before(child) { const i = this.parentNode.children.indexOf(this); child.parentNode = this.parentNode; this.parentNode.children.splice(i, 0, child); }
  remove() { if (this.parentNode) this.parentNode.children = this.parentNode.children.filter(x => x !== this); }
  setAttribute(name, value) { this.attributes[name] = String(value); if (name.startsWith('data-')) this.dataset[name.slice(5).replace(/-([a-z])/g, (_, c) => c.toUpperCase())] = String(value); }
  removeAttribute(name) { delete this.attributes[name]; }
  matches(selector) {
    const compound = selector.match(/^([a-z]+)(\[[^\]]+\])$/i);
    if (compound) return this.tagName === compound[1].toUpperCase() && this.matches(compound[2]);
    const attr = selector.match(/^\[([^=\]]+)(?:="([^"]*)")?\]$/);
    if (attr) return this.attributes[attr[1]] !== undefined && (attr[2] === undefined || this.attributes[attr[1]] === attr[2]);
    if (selector.startsWith('.')) return this.className.split(/\s+/).includes(selector.slice(1));
    if (selector.startsWith('#')) return this.attributes.id === selector.slice(1);
    return this.tagName === selector.toUpperCase();
  }
  querySelectorAll(selector) {
    const out = [];
    const visit = node => { for (const child of node.children) { if (child.matches(selector)) out.push(child); visit(child); } };
    visit(this);
    return out;
  }
  querySelector(selector) { return this.querySelectorAll(selector)[0] || null; }
}

function buildRoot() {
  const doc = new FakeDocument();
  const shell = new FakeElement('main', doc);
  const root = new FakeElement('div', doc); root.className = 'check-progress'; shell.append(root);
  const eyebrow = new FakeElement('span', doc); eyebrow.className = 'check-progress__eyebrow'; root.append(eyebrow);
  root.append(new FakeElement('h2', doc));
  const tape = new FakeElement('div', doc); tape.className = 'check-progress__tape'; root.append(tape);
  const segments = new FakeElement('div', doc); segments.className = 'check-progress__segments'; tape.append(segments);
  for (let i = 0; i < 5; i++) { const span = new FakeElement('span', doc); span.setAttribute('data-progress-segment', ''); segments.append(span); }
  const count = new FakeElement('span', doc); count.className = 'check-progress__count'; tape.append(count);
  const steps = new FakeElement('ol', doc); steps.className = 'check-progress__steps'; root.append(steps);
  for (let i = 0; i < 5; i++) {
    const li = new FakeElement('li', doc); li.setAttribute('data-progress-step', '');
    const name = new FakeElement('span', doc); name.setAttribute('data-progress-step-name', ''); li.append(name);
    steps.append(li);
  }
  const note = new FakeElement('p', doc); note.className = 'check-progress__note'; root.append(note);
  const live = new FakeElement('span', doc); live.setAttribute('data-check-live', ''); root.append(live);
  const buyer = new FakeElement('p', doc); buyer.setAttribute('data-evidence-status', 'buyer'); shell.append(buyer);
  const seller = new FakeElement('p', doc); seller.setAttribute('data-evidence-status', 'seller'); shell.append(seller);
  const video = new FakeElement('video', doc); video.setAttribute('data-evidence', 'seller'); shell.append(video);
  return { shell, root, video };
}

const c = { status: 'checking', evidence: { buyer: { label: 'Video unboxing pembeli' }, seller: { label: 'Video packing kamu' } }, findings: [] };
const steps = [
  { round: 1, stage: 1, step: 1, attempt: 1, status: 'done', label: 'Ambil detail retur', tool: 'returns.get_return_detail' },
  { round: 1, stage: 2, step: 1, attempt: 1, status: 'done', label: 'Buka video packing', tool: 'evidence.open_packing_video' },
  { round: 1, stage: 2, step: 2, attempt: 1, status: 'running', label: 'Lihat video unboxing pembeli', tool: 'evidence.open_buyer_evidence', started_at: '2026-01-01T00:02:00Z' },
  { round: 1, stage: 3, step: 1, attempt: 1, status: 'queued', label: 'Bandingkan bukti', tool: 'vision.compare_evidence' }
];

test('five status updates patch the same panel and media node without fetches', () => {
  const { shell, root, video } = buildRoot();
  let fetches = 0;
  const fetchBefore = globalThis.fetch;
  globalThis.fetch = () => { fetches += 1; };
  try {
    for (let i = 0; i < 5; i++) {
      patchCheckProgress(root, c, steps);
      patchEvidenceStatuses(shell, c, steps);
      assert.strictEqual(shell.querySelector('.check-progress'), root);
      assert.strictEqual(shell.querySelector('video[data-evidence]'), video);
    }
  } finally {
    globalThis.fetch = fetchBefore;
  }
  assert.equal(fetches, 0);
});

test('timer and polling patch without replacing the progress mount', () => {
  const view = readFileSync(new URL('../js/views/case.js', import.meta.url), 'utf8');
  assert.match(view, /elapsed\.textContent =/);
  assert.match(view, /patchCheckProgress\(root, c, steps, tapeMemory\)/);
  assert.match(view, /patchEvidenceStatuses\(app, c, steps, tapeMemory\)/);
  assert.match(view, /document\.addEventListener\('visibilitychange'/);
  assert.match(view, /setInterval\(\(\) => load\(true\), 2500\)/);
});
