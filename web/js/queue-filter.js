export const QUEUE_FILTERS = [
  ['all', 'Semua'],
  ['needs_decision', 'Perlu keputusan'],
  ['not_checked', 'Belum dicek'],
  ['check_failed', 'Gagal'],
  ['checking', 'Sedang dicek'],
  ['waiting_buyer', 'Menunggu pembeli'],
  ['appeal_in_progress', 'Banding'],
  ['done', 'Selesai']
];

export function normalizeQueueFilter(status) {
  return QUEUE_FILTERS.some(([key]) => key === status) ? status : 'all';
}

export function filterQueue(cases, query = '', status = 'all') {
  const q = String(query || '').trim().toLowerCase();
  const filter = normalizeQueueFilter(status);
  return (cases || []).filter(c => {
    if (filter !== 'all' && (filter === 'waiting_buyer' ? !['waiting_buyer', 'awaiting_buyer'].includes(c.status) : c.status !== filter)) return false;
    if (!q) return true;
    return [c.item && c.item.name, c.order_sn, c.id]
      .some(value => String(value || '').toLowerCase().includes(q));
  });
}

export function queueHash(query = '', status = 'all') {
  const params = new URLSearchParams();
  const q = String(query || '').trim();
  const filter = normalizeQueueFilter(status);
  if (q) params.set('q', q);
  if (filter !== 'all') params.set('status', filter);
  const encoded = params.toString();
  return `#/antrean${encoded ? `?${encoded}` : ''}`;
}
