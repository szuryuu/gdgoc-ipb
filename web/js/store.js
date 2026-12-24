// Keadaan bersama: sesi, ringkasan kasus, dan kapabilitas fitur.
export const store = { session: null, cases: null, caps: null };
const listeners = new Set();

export function setSession(s) { store.session = s; emit(); }
export function setCases(c) { store.cases = c; emit(); }
export function setCaps(c) { store.caps = c; emit(); }
export function subscribe(fn) { listeners.add(fn); return () => listeners.delete(fn); }
function emit() { listeners.forEach(fn => fn(store)); }

// Urutan tenggat terdekat dulu; tanpa tenggat paling akhir.
export const byDeadline = (a, b) => Date.parse(a.deadline_at || '9999') - Date.parse(b.deadline_at || '9999');

// Kasus yang butuh keputusan seller sekarang.
export function needsDecision(cases) {
  return (cases || []).filter(c => c.status === 'needs_decision');
}

// Kasus yang perlu perhatian di antrean: belum diperiksa, gagal, atau tertahan kuota.
export function needsAttention(cases) {
  return (cases || []).filter(c =>
    ['needs_decision', 'not_checked', 'check_failed'].includes(c.status) ||
    (c.status === 'checking' && c.quota_blocked)
  );
}

// Kasus perlu keputusan yang tenggatnya kurang dari 2 jam (badge merah di header).
export function urgentCases(cases, now = Date.now()) {
  return (cases || []).filter(c => c.status === 'needs_decision' && c.deadline_at && Date.parse(c.deadline_at) - now < 2 * 3600e3);
}

// Kasus perlu keputusan yang tenggatnya kurang dari 2 jam.
export function mostUrgent(cases, now = Date.now()) {
  return urgentCases(cases, now).sort((a, b) => Date.parse(a.deadline_at) - Date.parse(b.deadline_at))[0] || null;
}
