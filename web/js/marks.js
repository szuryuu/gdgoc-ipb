// Atur posisi penanda supaya label tidak bertumpuk. Masuk dan keluar dalam piksel, urutan tetap.
export function spreadMarks(positions, width, gap) {
  const order = positions.map((x, i) => ({ x: Math.min(width, Math.max(0, x)), i })).sort((a, b) => a.x - b.x || a.i - b.i);
  const space = order.length > 1 ? Math.min(gap, width / (order.length - 1)) : 0;
  order.forEach((m, k) => { if (k) m.x = Math.max(m.x, order[k - 1].x + space); });
  for (let k = order.length - 1; k >= 0; k--) order[k].x = Math.min(order[k].x, k === order.length - 1 ? width : order[k + 1].x - space);
  const out = [];
  order.forEach(m => { out[m.i] = m.x; });
  return out;
}
