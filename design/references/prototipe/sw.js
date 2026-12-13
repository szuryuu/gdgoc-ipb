// Service worker minimal supaya aplikasi bisa dipasang. Sengaja tanpa cache:
// antrean dan tenggat harus selalu dari server, data basi lebih berbahaya daripada halaman gagal dimuat.
self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', e => e.waitUntil(self.clients.claim()));
self.addEventListener('fetch', () => {});
