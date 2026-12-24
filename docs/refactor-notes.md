# Catatan refactor: lebih ringan dan mulus

Branch `refactor/lighter-smoother`, dari `main` di `7c9457f` (sama dengan `origin/main`, sudah memuat PR #19 "Feat/check progress tape"). Branch lokal `feat/check-progress-tape` tidak ada, jadi masuknya fitur itu dipastikan lewat commit merge PR #19 di riwayat `main`. `git fetch` lewat SSH gagal; yang dipakai adalah hasil fetch yang sudah ada.

Tujuan: aplikasi lebih ringan dan mulus tanpa mengubah perilaku, tampilan, teks, API, skema DB, atau prompt model. Tidak ada file di `design/` dan `example/` yang disentuh. Satu-satunya berkas baru di `docs/` adalah catatan ini; `docs/FACTS.md` hanya diperbarui lewat `make facts`.

## Commit

Urutan dari yang paling lama. Setiap commit lulus `make lint`, `make test-web`, `REQUIRE_DB=1 make test`, `go build ./...`, dan `go vet ./...`. Tes Go awalnya memakai cache bawaan `go test` (paket yang tidak berubah tidak diulang); mulai commit `af8f306` dan di akhir branch dijalankan dengan `-count=1`.

| Commit | Ringkasan | Alasan |
|---|---|---|
| `c7d75e6` refactor(web): load fixture API only in fixture mode | `api.js` memuat `api-fixture.js` lewat `import()` hanya di mode fixture | Produksi (mode http) ikut mengunduh `api-fixture`, `fixtures`, `fixtures-trace`, `media` (±68 KB JS) yang tidak pernah dipakai |
| `4ea4392` refactor(web): share duplicated helpers | `byDeadline` ke `store.js`, `mmss()` ke `ui.js`, tampilan waktu berjalan di halaman kasus memakai `formatElapsed`/`elapsedSeconds`, file fixture memakai `rp()` dari `ui.js` | Satu definisi per helper; hasil tampilan sama |
| `08c40b7` refactor(web): remove unused exports and CSS selectors | Hapus `mediaKeys`, `hasTrace`, re-export `fmtDate` di `approval.js`, dan aturan CSS `.calm`, `.b-neutral`, `.st-empty`, `.mascot-stack`, `.process` | Tidak ada pemakai di `web/js` maupun `index.html` (dicek dengan grep dan skrip pencarian nama kelas, termasuk kelas dinamis) |
| `bf3f56b` refactor(web): close queue stream and guard telegram poll on leave | Aliran SSE antrean ditutup lewat `ctx.onCleanup`; poll Telegram tidak menimpa halaman lain bila balasan datang setelah pindah halaman | Aliran SSE antrean tetap terbuka setelah pindah halaman sampai antrean dirender lagi; balasan poll yang telat bisa menimpa halaman berikutnya |
| `73e7e60` refactor(web): skip unchanged header DOM writes | `updateHeader` hanya menulis teks/HTML bila isinya berubah | Fungsi ini jalan tiap 30 detik dan tiap store berubah, dan selalu menulis ulang `innerHTML` pil Telegram |
| `f3fc1fd` refactor(web): drop unused trace clock helper and import | Hapus `clock` di `trace.js` dan impor `I` di `main.js` | Tidak terpakai |
| `37ae0c9` refactor(go): remove dead mentionsFile and unused session context | Hapus `mentionsFile`, `auth.WithSession`, `auth.FromContext`; `authed` tidak lagi mengkloning request | Sesi disimpan di context tetapi tidak ada yang membacanya |
| `4e4057f` refactor(events): delete hub keys when the last subscriber leaves | `Hub.Subscribe` menghapus kunci map saat pelanggan terakhir keluar, plus tes | Kunci tiap kasus menumpuk di map selama proses hidup |
| `af8f306` refactor(agent): log best-effort write errors instead of dropping them | `warnIf` mencatat galat tulis (selesai/gagal/tunda, cache analisis, panggilan model, antrean) yang tadinya `_ =` | Kegagalan tulis tidak terlihat sama sekali; alur, retry, dan kuota tidak berubah |
| `a7d0ad6` refactor(httpapi): log best-effort approval write errors | `logWriteErr` untuk rollback token, status approval, status kasus, audit, dan trace di jalur approval | Sama: tadinya hilang diam-diam setelah pengiriman ke marketplace |
| `5bba89f` refactor(casesync): fetch return details before opening the transaction | `Sync` mengambil semua detail retur sebelum `Begin` | Kunci baris toko dan koneksi DB tidak ditahan selama N panggilan ke marketplace; urutan tulis dan penanganan galat sama |
| `dc4c1bd` refactor(web): load the conditions view only in fixture mode | `views/conditions.js` dimuat lewat `import()` hanya di mode fixture | Halaman itu `fixtureOnly`, produksi tidak pernah menampilkannya |
| `fceca98` test(web): guard lazy loading of fixture modules | Tes yang memastikan `api.js` dan `main.js` tidak mengimpor modul fixture secara statis | Menjaga penghematan di atas |

Commit terakhir di branch ini adalah catatan ini dan `chore: regenerate project facts` (hanya `commit_count`, `go_test_count`, dan `web_test_count` yang berubah).

## Ukuran

| | Sebelum | Sesudah |
|---|---|---|
| `web/js` (semua berkas, byte) | 288.047 | 287.987 |
| `web/js` yang diunduh di produksi (mode http, byte) | 288.047 | 212.907 (-75.140, -26%) |
| `web/css` (byte) | 79.159 | 78.584 |
| Go, semua berkas `.go` (baris) | 25.297 | 25.333 |
| Go, tanpa `_test.go` (baris) | 15.099 | 15.106 |
| Go, hanya `_test.go` (baris) | 10.198 | 10.227 |

Ukuran di disk hampir sama karena modul fixture tetap ada di repo; yang berkurang adalah apa yang diunduh browser di produksi. Baris Go naik 36: logging galat yang tadinya ditelan dan satu tes baru (`internal/app/events/hub_test.go`) lebih banyak daripada kode mati yang dihapus. Angka "diunduh di produksi" menjumlah semua berkas `web/js` kecuali `api-fixture.js`, `fixtures.js`, `fixtures-trace.js`, `media.js`, dan `views/conditions.js` (75.080 byte). Jumlah permintaan JS di produksi turun dari 32 menjadi 27 berkas.

## Hasil tes terakhir

Dijalankan di akhir branch (log di `var/final-verify.log`, tidak di-commit):

- `make lint`: lulus (`go vet`, `tokens.css` sesuai `tokens.json`, `gofmt` bersih, tanpa warna heks baru).
- `make test-web`: 52 lulus, 0 gagal.
- `GOFLAGS=-count=1 REQUIRE_DB=1 make test`: seluruh 17 paket bertes `ok` (tanpa cache), memakai Postgres yang sudah berjalan.
- `go build ./...` dan `go vet ./...`: lulus.
- `scripts/secret-scan.sh`: lulus.
- Browser (mode fixture, desktop 1280 dan mobile 390): kunjungan ke semua rute (`/antrean`, `R-01` sampai `R-08`, `/unggah`, `/riwayat`, `/harga`, `/telegram`, `/hubungkan`, `/kondisi`, `/uji-kasus`, halaman 404) tanpa error konsol dan tanpa exception. Mode http (server statis dengan `<meta content="http">`): tidak ada permintaan ke `api-fixture`, `fixtures*`, `media`, atau `conditions`. Tangkapan layar di `var/shots/` (tidak di-commit).

Tidak dicoba: mode http dengan backend sungguhan. Kontainer `app` di `localhost:8080` masih membawa build lama; perlu `docker compose up --build app` untuk melihat perubahan ini.

## Sengaja tidak diubah

Aturan dari prompt: ragu berarti dibiarkan.

**Backend, performa (perilaku akan berubah, perlu keputusan):**

- `internal/app/casesync/casesync.go:64` (`Sync`) memanggil `GetReturnDetail` untuk setiap retur, dan `Sync` dipanggil di `GET /api/cases` (`internal/app/httpapi/cases.go:96`) dan di `GET /api/cases/{id}` (`cases.go:386`). Karena halaman kasus melakukan polling tiap 2,5 detik selama pemeriksaan (`web/js/views/case.js:308`), satu tab terbuka bisa memicu 1 + N panggilan ke marketplace tiap 2,5 detik. Ini penghambat kehalusan terbesar yang saya temukan. Perbaikannya mengubah kesegaran data (lewati retur yang `update_time`-nya tidak berubah, atau batasi frekuensi sinkron per toko), jadi tidak saya lakukan.
- `internal/app/agent/queue.go:71` (`enqueueAll`) dan `:131` (`Enqueue`): dua query per toko tiap 30 detik, dan `Enqueue` juga dipanggil dari `listCases`. Wajar untuk jumlah toko sekarang; satu query gabungan butuh perubahan `db/queries` dan `sqlc`.
- `internal/app/httpapi/httpapi.go:161`: berkas statis disajikan `http.FileServerFS` atas `embed.FS` tanpa `Last-Modified`, `ETag`, `Cache-Control`, atau gzip (dicek dengan `curl -I` ke `localhost:8080/js/main.js`). Tiap muat halaman mengunduh ulang semua modul JS. Menambah cache atau gzip mengubah perilaku server dan butuh strategi versi berkas, jadi hanya dicatat.
- `internal/platform/serve.go:25`: `srv.Shutdown` menunggu koneksi SSE (`caseEvents`), yang hanya berhenti saat klien putus, jadi shutdown bisa menunggu sampai batas 10 detik lalu mengembalikan galat. Belum diuji; dugaan dari membaca kode.

**Backend, kode yang terlihat mati tapi tidak saya hapus:**

- `internal/app/agent/video_observation.go:245-265` (`incompleteVideoChecklistError`, `validateObservedVideoChecklist`, `isIncompleteVideoChecklist`) dan `internal/app/agent/run.go:569` (`fallbackObservation`): hanya dipakai tes (`video_observation_test.go:228`, `agent_test.go:1979`). Mungkin sisa alur lama atau persiapan fitur; menghapusnya berarti menghapus tes.
- `internal/app/returns/shopee.go:19` (`NewShopeeClient`): hanya dipakai `client_test.go`; placeholder klien Shopee asli.
- Tipe dan fungsi hasil sqlc di `internal/app/store` (`models.go`, `db.go:WithTx`) yang tidak dipakai: berkas hasil generate, tidak disentuh.

**Backend, galat yang masih ditelan (sengaja, best-effort atau tidak berisiko):**

- Pembersihan berkala `internal/app/auth/auth.go:162,193` dan `internal/app/scheduler/demo_cleanup.go:52`.
- Hasil `r.step(...)` (tulis langkah trace) diabaikan di `agent/analyze.go`, `agent/run.go`, `agent/queue.go`; jumlah titiknya banyak dan sebagian memang tidak boleh menghentikan alur.
- `internal/app/httpapi/approvals.go:816` (`nextTraceAttempt` mengabaikan galat `Scan`) dan `json.Marshal`/`json.Unmarshal` yang diabaikan di `casesync`, `httpapi`, `mock/state`.
- `os.Remove`/`Close` di `httpapi/uploads.go` dan `httpapi/testcase.go`.

**Frontend:**

- `web/js/views/queue.js:265` (`rerender` setelah SSE `done`) memanggil `render(ctx, app)` penuh: antrean berkedip ke kerangka dulu, dan kata kunci/filter yang sedang diketik hilang karena `ctx.query` (baris 131, 156, 231) masih nilai saat halaman dibuka, bukan URL terbaru. Memperbaikinya mengubah perilaku.
- Selama pemeriksaan, `case.js:308` memakai polling 2,5 detik sekaligus SSE; keduanya memanggil `getCase` dan `getTrace`. Polling sengaja jadi cadangan SSE, jadi dibiarkan.
- Animasi CSS yang mengubah `background-position` (`.sk`, `app.css:146`; `.check-progress__seg--running`, `app.css:365`) dan transisi `width` (`.prog .bar i`, `app.css:605`) memicu paint/layout tiap frame. Menggantinya dengan `transform` mengubah markup atau tampilan.
- `band()` terduplikasi di `views/queue.js:70` dan `views/notfound.js:3`; `MAX` unggah 100 MB terduplikasi di `views/upload.js:3` dan `views/test-case.js:3`. `web/test/tape.test.mjs` membaca kode sumber kedua berkas dan mencari `brandTape('band__tape', 5)`, jadi memusatkan `band()` berarti mengubah tes. `MAX` hanya dua baris.
- `web/css/tokens.css` punya 16 token dasar yang tidak dirujuk `app.css` atau JS. Berkas itu hasil generate dari `design/tokens.json`.
- Modul JS lain (onboarding 17 KB, `google-g.js` 11 KB) tetap dimuat di awal; memuatnya malas mengubah waktu muat dan perlu diuji di jaringan lambat.

**Tes:**

- Tidak ada tes yang dihapus. Duplikasi yang ada (`seedData` di `internal/mock/api` dan `internal/mock/state`, rakitan `Deps` di `httpapi/approvals_test.go:32,57` dan `dispute_test.go:84`) kecil dan memusatkannya butuh paket pembantu baru; manfaatnya tidak sebanding dengan risiko mengubah isolasi tes.
- Satu tes ditambah: `internal/app/events/hub_test.go`; satu tes web: `web/test/lazy-fixtures.test.mjs`.

**Helper Go yang kembar di paket berbeda** (`pgtext`/`sp`/`ptrStr` di `httpapi` dan `agent`; `writeJSON` dan `safeEvidenceName` di `httpapi` dan `mock/api`): dibiarkan karena menyatukannya butuh paket bersama baru, dan `mock` sengaja terpisah dari aplikasi.

**Instruksi yang bertabrakan:** prompt melarang mengubah `docs/` kecuali `FACTS.md`, tetapi juga meminta laporan di `docs/refactor-notes.md`. Saya mengambil jalan konservatif: hanya membuat berkas baru ini, tidak mengubah berkas docs yang sudah ada selain `FACTS.md`.

## Risiko yang perlu dicek manual di browser

Rebuild dulu (`docker compose up --build app`), lalu pakai mode http dengan backend sungguhan:

1. Muat ulang `#/masuk`, masuk lewat toko contoh, buka antrean, satu kasus, Unggah, Riwayat, Harga. Di tab Network: tidak boleh ada `api-fixture.js`, `fixtures.js`, `fixtures-trace.js`, `media.js`, `conditions.js`. Konsol: 0 error. Buka `#/kondisi`: harus halaman "tidak ditemukan" seperti sebelumnya.
2. Aliran SSE antrean: dengan kasus berstatus "Sedang dicek", buka antrean lalu pindah ke Riwayat. Permintaan `/api/cases/{id}/events` dari antrean harus ditutup (tidak ada dua aliran untuk kasus yang sama saat membuka halaman kasus itu).
3. Telegram: hubungkan, lalu cepat pindah halaman sebelum konfirmasi. Header harus tetap memperbarui status ("Notifikasi Telegram aktif") dan halaman tujuan tidak boleh tertimpa kartu "Telegram terhubung".
4. Header: pil Telegram (aktif, belum, segera), angka di tab Antrean dan lonceng, panel lonceng setelah 30 detik, dan menu akun harus sama seperti sebelumnya, termasuk setelah keputusan diambil.
5. Waktu berjalan "m:ss" saat pemeriksaan di halaman kasus, dan durasi video "m:ss" di halaman Unggah.
6. Visual: halaman kasus di semua status, Riwayat, antrean kosong, dan 404 di 1280 dan 390 px; aturan CSS yang dihapus tidak boleh mengubah tampilan apa pun.
7. Log `app` (`docker compose logs app`): jalur approval kini mencatat `... gagal` bila penulisan setelah pengiriman gagal. Bila muncul rutin, itu masalah yang sebelumnya tersembunyi, bukan akibat refactor ini.
8. Buka antrean di dua tab bersamaan pada toko dengan banyak retur: sinkron kini mengambil detail sebelum mengunci toko; hasil akhir (nomor R-0x, urutan, bukti) harus sama.
