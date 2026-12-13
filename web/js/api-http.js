// Implementasi API sungguhan. Bentuk data: docs/API.md.
import { ApiError } from './errors.js';
import { deriveTrace } from './trace.js';

const HEADERS = { 'Accept': 'application/json', 'X-Requested-With': 'returjaga' };

async function req(method, path, body) {
  let res;
  try {
    res = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: body === undefined ? HEADERS : { ...HEADERS, 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body)
    });
  } catch (e) {
    throw new ApiError('network', 'Tidak bisa tersambung. Periksa internetmu, lalu coba lagi.', { status: 0, retryable: true });
  }
  if (res.status === 204) return null;
  let data = null;
  try { data = await res.json(); } catch (e) { /* respons kosong atau bukan JSON */ }
  if (!res.ok) {
    const err = (data && data.error) || {};
    throw new ApiError(err.code || (res.status >= 500 ? 'server_error' : 'unknown'),
      err.message || 'Belum bisa diproses. Coba lagi sebentar lagi.',
      { status: res.status, retryable: !!err.retryable, field: err.field });
  }
  return data;
}

export const httpApi = {
  mode: 'http',

  session: () => req('GET', '/api/session'),
  demoLogin: () => req('POST', '/api/session/demo'),
  googleLoginUrl: () => '/auth/google/start',
  logout: () => req('POST', '/api/session/logout'),

  connectShop: () => req('POST', '/api/shop/connect'),
  disconnectShop: () => req('POST', '/api/shop/disconnect'),

  telegramLink: () => req('POST', '/api/telegram/link'),
  telegramStatus: () => req('GET', '/api/telegram/status'),

  listCases: () => req('GET', '/api/cases').then(d => d.cases),
  getCase: id => req('GET', `/api/cases/${encodeURIComponent(id)}`),
  recheck: id => req('POST', `/api/cases/${encodeURIComponent(id)}/recheck`),

  // DRAF (docs/API.md "DRAF: trace kasus"). Selama server menjawab 501, linimasa diisi dari data kasus dan Riwayat keputusan
  // yang sudah ada; tahap yang belum punya data tampil "belum dimulai", tidak dikarang.
  async getTrace(id, c) {
    try {
      return await req('GET', `/api/cases/${encodeURIComponent(id)}/trace`);
    } catch (e) {
      if (e.code !== 'not_implemented') throw e;
      let audit = [];
      try { audit = await httpApi.audit(); } catch (x) { /* riwayat belum tersedia: langkah yang butuh datanya belum dimulai */ }
      return { case_id: id, derived: true, steps: deriveTrace(c, audit) };
    }
  },

  async watchCase(id, on) {
    // SSE belum dibuat sampai slice 3 (route menjawab 501). Periksa dulu dengan fetch biasa:
    // EventSource yang kena 501 dicatat browser sebagai galat konsol, fetch tidak.
    try {
      const probe = await fetch(`/api/cases/${encodeURIComponent(id)}/events`, { credentials: 'same-origin', headers: { Accept: 'text/event-stream' } });
      if (probe.status !== 200) return () => {};
    } catch (e) {
      return () => {};
    }
    const es = new EventSource(`/api/cases/${encodeURIComponent(id)}/events`, { withCredentials: true });
    const parse = fn => e => { try { fn(JSON.parse(e.data)); } catch (x) { /* abaikan event rusak */ } };
    es.addEventListener('step', parse(on.step || (() => {})));
    es.addEventListener('trace', parse(on.trace || (() => {})));      // DRAF: satu catatan trace per kejadian
    es.addEventListener('done', parse(d => { es.close(); (on.done || (() => {}))(d); }));
    es.addEventListener('failed', parse(d => { es.close(); (on.failed || (() => {}))(d); }));
    es.onerror = () => { if (es.readyState === EventSource.CLOSED && on.error) on.error(); };
    return () => es.close();
  },

  createApproval: (id, body) => req('POST', `/api/cases/${encodeURIComponent(id)}/approvals`, body),
  approve: (approvalId, payloadHash) => req('POST', `/api/approvals/${encodeURIComponent(approvalId)}/approve`, { payload_hash: payloadHash }),
  cancelApproval: approvalId => req('POST', `/api/approvals/${encodeURIComponent(approvalId)}/cancel`),

  audit: () => req('GET', '/api/audit').then(d => d.entries),

  upload({ order_sn, file }, onProgress) {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      const fd = new FormData();
      fd.append('order_sn', order_sn);
      fd.append('file', file);
      xhr.open('POST', '/api/uploads');
      xhr.withCredentials = true;
      xhr.setRequestHeader('X-Requested-With', 'returjaga');
      xhr.upload.onprogress = e => { if (e.lengthComputable && onProgress) onProgress(e.loaded / e.total); };
      xhr.onerror = () => reject(new ApiError('network', 'Koneksi terputus saat mengunggah.', { status: 0, retryable: true }));
      xhr.onload = () => {
        let data = null;
        try { data = JSON.parse(xhr.responseText); } catch (e) { /* bukan JSON */ }
        if (xhr.status >= 200 && xhr.status < 300) return resolve(data);
        const err = (data && data.error) || {};
        reject(new ApiError(err.code || 'server_error', err.message || 'Unggahan belum berhasil. Coba lagi sebentar lagi.', { status: xhr.status, field: err.field }));
      };
      xhr.send(fd);
    });
  }
};
