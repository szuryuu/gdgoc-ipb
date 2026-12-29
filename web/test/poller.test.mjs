import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import { POLL_FAST_MS, POLL_SLOW_MS, createPoller } from '../js/poller.js';
import { httpApi } from '../js/api-http.js';

function fakeTimers() {
  const log = [];
  let next = 1;
  const live = new Map();
  return {
    log, live,
    set: (fn, ms) => { const id = next++; live.set(id, ms); log.push(['set', ms]); return id; },
    clear: id => { if (live.delete(id)) log.push(['clear']); }
  };
}

test('fallback polling is slow only while the event stream is healthy', () => {
  assert.equal(POLL_FAST_MS, 2500);
  assert.equal(POLL_SLOW_MS, 15000);
  const t = fakeTimers();
  const poller = createPoller(() => {}, t);
  poller.start();
  assert.deepEqual([...t.live.values()], [2500]);
  poller.streamUp();
  assert.deepEqual([...t.live.values()], [15000]);
  poller.streamDown();
  assert.deepEqual([...t.live.values()], [2500]);
  poller.streamUp();
  poller.stop();
  assert.equal(t.live.size, 0);
  assert.equal(poller.active, false);
  poller.streamUp();   // setelah stop, aliran yang telat tidak menghidupkan polling lagi
  poller.streamDown();
  assert.equal(t.live.size, 0);
});

test('http watchCase reports stream open and drop, and closes on done', () => {
  const made = [];
  globalThis.EventSource = class {
    static CLOSED = 2;
    constructor(url) { this.url = url; this.readyState = 0; this.closed = false; this.listeners = {}; made.push(this); }
    addEventListener(name, fn) { this.listeners[name] = fn; }
    close() { this.closed = true; this.readyState = 2; }
  };
  try {
    const events = [];
    const stop = httpApi.watchCase('R-01', { open: () => events.push('open'), drop: () => events.push('drop'), error: () => events.push('error') });
    const es = made[0];
    es.onopen();
    es.readyState = 0; es.onerror();            // putus sementara, browser menyambung ulang
    es.onopen();
    es.readyState = 2; es.onerror();            // ditutup untuk selamanya
    assert.deepEqual(events, ['open', 'drop', 'open', 'drop', 'error']);
    stop();
    assert.equal(es.closed, true);
  } finally {
    delete globalThis.EventSource;
  }
});

test('case view wires the stream state to the poller', () => {
  const view = readFileSync(new URL('../js/views/case.js', import.meta.url), 'utf8');
  assert.match(view, /open: \(\) => poller\.streamUp\(\)/);
  assert.match(view, /drop: \(\) => poller\.streamDown\(\)/);
});

test('default timers are wrapped: window.setInterval throws Illegal invocation when called as a method', () => {
  const src = readFileSync(new URL('../js/poller.js', import.meta.url), 'utf8');
  assert.match(src, /set: \(fn, ms\) => setInterval\(fn, ms\)/);
  assert.match(src, /clear: id => clearInterval\(id\)/);
});
