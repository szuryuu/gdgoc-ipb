// Polling cadangan halaman kasus. SSE adalah jalur utama: selama aliran tersambung, polling hanya
// berjaga-jaga (15 dtk); begitu aliran putus kembali ke 2,5 dtk sampai tersambung lagi.
export const POLL_FAST_MS = 2500;
export const POLL_SLOW_MS = 15000;

export function createPoller(tick, timers = { set: (fn, ms) => setInterval(fn, ms), clear: id => clearInterval(id) }) {
  let timer = null;
  const every = ms => { timers.clear(timer); timer = timers.set(tick, ms); };
  return {
    get active() { return timer !== null; },
    start() { every(POLL_FAST_MS); },
    stop() { timers.clear(timer); timer = null; },
    streamUp() { if (timer !== null) every(POLL_SLOW_MS); },
    streamDown() { if (timer !== null) every(POLL_FAST_MS); }
  };
}
