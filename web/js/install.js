// Pasang sebagai aplikasi (PWA). Tanpa mode offline: antrean selalu diambil dari server.
import { modal } from './ui.js';
import { PRODUCT_NAME } from './brand.js';

let deferred = null;
addEventListener('beforeinstallprompt', e => { e.preventDefault(); deferred = e; });
addEventListener('appinstalled', () => { deferred = null; install.dismiss(); });

const KEY = 'saksiretur.install.dismissed';
const read = () => { try { return localStorage.getItem(KEY) === '1'; } catch (e) { return false; } };

export const install = {
  get available() { return !!deferred; },
  get dismissed() { return read(); },
  dismiss() { try { localStorage.setItem(KEY, '1'); } catch (e) { /* penyimpanan tidak tersedia */ } },
  async prompt() {
    if (deferred) {
      deferred.prompt();
      const r = await deferred.userChoice;
      deferred = null;
      if (r.outcome === 'accepted') this.dismiss();
      return r.outcome === 'accepted';
    }
    await modal({
      title: `Pasang ${PRODUCT_NAME} di HP`,
      body: `<ol class="howto">
        <li><b>Chrome di Android:</b> buka menu titik tiga, lalu pilih <b>Instal aplikasi</b>.</li>
        <li><b>Safari di iPhone:</b> ketuk tombol Bagikan, lalu pilih <b>Tambah ke Layar Utama</b>.</li>
      </ol>`,
      actions: [{ label: 'Mengerti', kind: 'pri', value: true }]
    });
    return false;
  }
};
