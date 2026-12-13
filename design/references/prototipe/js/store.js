// Keadaan bersama: sesi dan ringkasan kasus (dipakai header untuk jumlah dan peringatan).
export const store = { session: null, cases: null };
const listeners = new Set();

export function setSession(s) { store.session = s; emit(); }
export function setCases(c) { store.cases = c; emit(); }
export function subscribe(fn) { listeners.add(fn); return () => listeners.delete(fn); }
function emit() { listeners.forEach(fn => fn(store)); }

// Kasus yang butuh keputusan seller sekarang.
export function needsDecision(cases) {
  return (cases || []).filter(c => c.status === 'needs_decision');
}

// Kasus perlu keputusan yang tenggatnya kurang dari 2 jam.
export function mostUrgent(cases, now = Date.now()) {
  const list = (cases || []).filter(c => c.status === 'needs_decision' && c.deadline_at)
    .sort((a, b) => Date.parse(a.deadline_at) - Date.parse(b.deadline_at));
  const top = list[0];
  if (!top) return null;
  return Date.parse(top.deadline_at) - now < 2 * 3600e3 ? top : null;
}
