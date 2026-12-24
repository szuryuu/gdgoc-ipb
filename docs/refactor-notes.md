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

---

# Tindak lanjut: sinkron, berkas statis, dan perbaikan dari uji browser

Branch `fix/sync-and-static`, dari `main` di `9d5161f` (= `origin/main`, sudah memuat PR #20 `refactor/lighter-smoother`). Tidak ada commit ke `main`, tidak ada merge, rebase, atau push.

**Catatan awal.** Salinan lokal `origin/main` masih di `7c9457f` (sebelum PR #20 digabung, 17.48 UTC) dan `git fetch` lewat SSH gagal. Karena itu `git fetch origin` dijalankan sekali lewat HTTPS dengan penulisan ulang URL satu kali jalan (`git -c url."https://github.com/".insteadOf="git@github.com:" fetch origin`, tanpa mengubah konfigurasi remote), lalu `git merge --ff-only origin/main`. Hasilnya `HEAD == origin/main == 9d5161f`.

## Commit

Urutan dari yang paling lama. Setiap commit lulus `make lint`, `make test-web`, `GOFLAGS=-count=1 REQUIRE_DB=1 make test`, `go build ./...`, `go vet ./...`, dan `scripts/secret-scan.sh`.

| Commit | Ringkasan |
|---|---|
| `fa42771` fix(agent): make video preprocessing work with container ffmpeg | Penyebabnya bukan letak `-autorotate` (sudah sebelum `-i`), melainkan di ffmpeg 6.x opsi itu menerima nilai, jadi `-autorotate` tanpa nilai memakan `-i` sesudahnya dan seluruh perintah gagal. Opsi dihapus (autorotate sudah bawaan). Args dipindah ke `transcodeArgs`. Tes baru: video sintetis normal tidak boleh jatuh ke berkas asli, dan args tidak memuat `autorotate`. |
| `cef7043` fix(case): keep tape progress monotonic | `createProgressMemory` menyimpan segmen yang sudah selesai dan posisi aktif tertinggi per pemeriksaan. Direset hanya saat belum dicek, saat mulai lagi setelah gagal, atau saat `check_started_at` berganti. Snapshot trace yang kosong atau telat dan langkah packing yang aktif lagi tidak menurunkan angka X/Y. |
| `9cc81a4` perf(sync): stop syncing marketplace on every case read | Lihat bagian Sinkron di bawah. Ada migrasi baru `00014_marketplace_update_time.sql`. |
| `d747f6c` perf(case): slower fallback polling while events stream is healthy | `web/js/poller.js`: polling 15 dtk selama SSE tersambung (`onopen`), 2,5 dtk begitu putus (`onerror`) sampai tersambung lagi. |
| `d378296` fix(queue): keep filters and avoid full re-render on live updates | Setelah SSE `done`/`failed`, daftar, hitungan chip, dan ringkasan diganti di tempat dari `listCases()`; kata kunci dan status berasal dari keadaan tampilan yang hidup, bukan `ctx.query` yang basi. Tidak ada kilatan skeleton. |
| `db9ae0d` perf(web): gzip and etag for static assets | `internal/app/httpapi/static.go`: ETag dari hash isi (dihitung sekali saat start), gzip untuk js/css/svg/html/manifest, 304 untuk `If-None-Match`, `Cache-Control` `no-cache` untuk index dan (awalnya) `public, max-age=3600` untuk aset lain; aturan itu diganti `no-cache` untuk semua berkas oleh `3d5b3e7` (lihat Susulan). Respons `/api/` bawaannya `no-store`. |
| `d4e020f` fix(platform): close event streams on shutdown | `Serve` memasang sinyal shutdown di `BaseContext`; `caseEvents` selesai begitu `Shutdown` dimulai. Request biasa tetap diselesaikan. |

## Poin 0: pra-proses video di container

Dijalankan di dalam container `app` (ffmpeg 6.1.2 Alpine, libx264), video sintetis `testsrc` 1080p 30 dtk dibuat di `/tmp` container:

| | Ukuran | Resolusi | fps | Durasi |
|---|---|---|---|---|
| Asli | 5.118.312 byte | 1920x1080 | 30 | 30,000 dtk |
| Hasil pra-proses | 2.957.808 byte (-42%) | 720x406 | 15 | 30,000 dtk |

Rotasi: video 1920x1080 bertanda rotasi 90° menjadi 406x720 (tegak), jadi rotasi tetap diterapkan. Sebelum perbaikan, perintah yang sama di container gagal dengan `Option autorotate ... cannot be applied to output url`.

Tes Go yang sama dijalankan di container (biner tes statis dari `go test -c`, disalin ke `/tmp` container lalu dihapus): `TestTranscodeVideoAppliesRotation`, `TestPrepareVideoDoesNotFallBackForNormalSyntheticVideo`, `TestTranscodeArgsAvoidAutorotateFlag`, dan tes fallback lainnya lulus. **Satu tes lama gagal di container**: `TestTranscodeVideoDownscalesAndPreservesDuration` mengharuskan hasil di bawah separuh ukuran sumber, padahal sumber sintetis dari libx264 dengan `-b:v 20M` hanya 5 MB (di host encodernya `libopenh264`, yang membuat sumber jauh lebih besar). Itu masalah asumsi tes, bukan transcode (resolusi, fps, dan durasinya lulus); diperbaiki di susulan `dccd452` (lihat Susulan).

## Poin 1: sinkron marketplace

- `GET /api/cases/{id}` hanya membaca DB.
- `GET /api/cases` (dan sinkron awal di `GET /api/orders` tanpa kata kunci) memakai `SyncIfStale(30 dtk)`: paling sering sekali per toko, satu sinkron per toko pada satu waktu (panggilan serentak menunggu lalu memakai hasilnya). Setelah sinkron gagal, galatnya dikembalikan 5 dtk tanpa mencoba lagi.
- Penjadwal latar `scheduler.RunShopSync` menyinkronkan toko aktif tiap 60 dtk. "Toko aktif" = ada permintaan terautentikasi dalam 30 menit terakhir (dicatat di memori lewat `authed`). Tabel `sessions` tidak punya kolom aktivitas terakhir, jadi ini lebih akurat daripada `created_at`, tetapi hilang saat restart sampai ada permintaan berikutnya.
- Approval terkirim, Uji Kasus dibuat, dan hasil banding demo memanggil `SyncReturn`: satu `get_return_detail`, tanpa daftar.
- Retur yang `update_time` dan statusnya sama dengan sinkron terakhir dilewati (detail dan UPDATE). Nilai terakhir disimpan di kolom baru `cases.marketplace_update_time`; baris lama (0) diambil sekali. Perubahan status dalam detik yang sama tetap terdeteksi lewat perbandingan status.
- Tes: 10 GET kasus = 0 panggilan; antrean dibatasi 30 dtk (dan toko lain punya batasnya sendiri); retur tanpa perubahan tidak diambil detailnya; perubahan di mock terlihat setelah penjadwal jalan; Uji Kasus langsung muncul (tes ini gagal bila `SyncReturn` diganti sinkron berbatas); approval = 1 detail dan 0 daftar; 10 panggilan serentak = 1 sinkron; skenario 60 detik di bawah.

**Panggilan ke marketplace, satu tab halaman kasus terbuka 60 detik selama pemeriksaan** (toko sudah pernah membuka antrean; seed 8 retur; muat halaman = `GET kasus` + `GET antrean`, lalu 24 polling 2,5 dtk; panggilan dihitung di klien `returns.Client` terhadap server mock sungguhan di dalam proses tes):

| | Daftar retur | Detail retur | Total |
|---|---|---|---|
| Sebelum (`cef7043`, skrip yang sama) | 26 | 208 | 234 |
| Sesudah | 1 (tick penjadwal) | 0 | 1 |

Toko yang belum pernah disinkron membayar satu sinkron penuh (1 daftar + 8 detail = 9) pada permintaan antrean pertamanya; sesudah itu hanya daftar retur tiap 60 dtk selama tab aktif. Polling halaman kasus sendiri turun dari 2,5 dtk ke 15 dtk selama SSE sehat (poin 2), jadi `getCase`/`getTrace` ke app turun dari 24 menjadi 4 dalam 60 dtk. Pengukuran memakai tes, bukan log: mock tidak mencatat per-request.

## Poin 3 dan 4: verifikasi

- Browser mode fixture, 1280 dan 390 (tangkapan di `var/`, tidak di-commit): halaman kasus (progres lakban), antrean setelah SSE `done` (dengan `api.mode` dipaksa `http` lewat konsol karena antrean sengaja tidak mengawasi SSE di mode fixture): kata kunci `sandal` dan hash `#/antrean?q=sandal` tetap, 0 skeleton, baris R-02 berubah ke "Perlu keputusanmu", chip dan ringkasan ikut berubah; filter "Sedang dicek" tetap terpilih dan menampilkan keadaan kosong. 0 error konsol. Pengujian browser menemukan `Illegal invocation` pada `poller.js` (`clearInterval` dipanggil sebagai method objek); diperbaiki sebelum commit poin 2 dan dijaga tes.
- Container `app` dibangun ulang (`docker compose up -d --build --no-deps app`, tanpa `down` atau volume). Mode http sungguhan di `localhost:8080`: `main.js` 9.422 -> 3.562 byte, `app.css` 73.184 -> 15.249 byte, seluruh JS+CSS yang dimuat di mode http (31 berkas) 294.873 -> 93.221 byte (-68%); 304 untuk `If-None-Match`; `/api/` `no-store` (nilai `Cache-Control` aset di sini masih `max-age=3600`; sudah diganti, lihat Susulan). Masuk toko contoh, antrean, R-03/R-05/R-08, Riwayat, Harga, Unggah: 0 error konsol; di browser `encodedBodySize` lebih kecil daripada `decodedBodySize`.
- Migrasi `00014` ikut berjalan di DB pengembangan (hanya menambah kolom `DEFAULT 0`). Sesi toko contoh yang dibuat uji browser dibersihkan otomatis oleh `RunDemoCleanup` setelah 24 jam idle.

## Hasil tes terakhir

Di akhir branch (lihat juga `make facts`):

- `make lint`: lulus.
- `make test-web`: 62 lulus, 0 gagal (nilai ini tidak berubah oleh susulan).
- `GOFLAGS=-count=1 REQUIRE_DB=1 make test`: seluruh paket `ok`; `casesync`, `httpapi`, dan `scheduler` juga lulus dengan `-race`.
- `go build ./...`, `go vet ./...`, `scripts/secret-scan.sh`: lulus.

## Yang dilewati atau belum pasti

Tidak ada poin yang dilewati; semuanya selesai dalam batas dua percobaan (hanya poin 2 butuh percobaan kedua, untuk bug `Illegal invocation` yang ketahuan di browser sebelum commit). Hal yang perlu diketahui:

- **Poin 0b**: penyebab kedipan 3/5 -> 1/5 -> 3/5 tidak direproduksi di tumpukan sungguhan (butuh pemeriksaan Gemini). Perbaikannya di tampilan (angka dan segmen tidak mundur), jadi apa pun sumbernya, tampilannya tidak mundur. Penyebut Y (jumlah segmen) belum dibuat monoton; ia hanya berubah bila segmen video pembeli bertambah.
- **Poin 2** di mode fixture tetap 2,5 dtk karena fixture tidak punya SSE sungguhan.
- **Poin 5** hanya diuji lewat tes Go (server uji dan `serveListener`), bukan di container: memegang aliran SSE terbuka butuh kasus berstatus `checking`, yang berarti memicu Gemini atau mengubah data pengembangan.
- **Poin 1**: waktu sinkron terakhir dan daftar toko aktif disimpan di memori proses (satu instance). Dengan lebih dari satu instance, batas 30 dtk berlaku per instance. Empat tes Go lama diubah agar sesuai perilaku baru (tiga di `casesync_test.go` menaikkan `update_time` saat data marketplace berubah, satu di `events_test.go` memajukan jam sinkron) dan dua tes web yang mencocokkan kode sumber (`case-patch.test.mjs`, `case-status.test.mjs`) mengikuti nama baru (`tapeMemory`, `poller`); tidak ada tes yang dihapus. `TestListCasesMarketplaceDown` sempat lulus tanpa memicu sinkron (antrean kedua dalam 30 dtk); jalur gagalnya diuji lagi di susulan `00b9462`.
- `internal/app/agent/queue.go` memanggil `Enqueue` di `GET /api/cases/{id}` dan `GET /api/cases` seperti sebelumnya (hanya DB); tidak diubah.
- Berkas yang tidak disentuh: `example/` (tidak terlacak), `design/`, `.env`, `var/` (hanya tangkapan layar dan skrip bantu lokal di dalamnya).

## Susulan sebelum push

Empat commit tambahan di branch yang sama (`fix/sync-and-static`), dibuat sesudah laporan di atas. Setiap commit lulus `make lint`, `make test-web`, `GOFLAGS=-count=1 REQUIRE_DB=1 make test`, `go build ./...`, `go vet ./...`, dan `scripts/secret-scan.sh`.

| Commit | Ringkasan |
|---|---|
| `3d5b3e7` fix(web): revalidate static assets on every load | Semua berkas statis, bukan hanya `index.html`, memakai `Cache-Control: no-cache`; ETag, 304, dan gzip tidak berubah. Alasannya: URL tanpa sidik jari plus `max-age` bisa mencampur modul JS lama dan baru setelah deploy. Konstanta `cacheControl` tunggal menggantikan dua nilai (parameter `cache` dihapus dari `newAsset`). Tes header diperbarui, ditambah satu tes yang menelusuri seluruh `web.FS` (font, gambar, JS, CSS) dan memastikan tiap berkas `no-cache` dengan ETag. |
| `dccd452` test(agent): assert preprocessing targets instead of size ratio | Syarat "hasil < separuh sumber" diganti: sisi panjang <= 720, fps 15, durasi +-0,1 dtk, dan bitrate <= target + 15%. Target dibaca dari `-b:v` di `transcodeArgs` (perintah yang sungguh dijalankan). Sumber diganti `testsrc2` 8 Mbps (banyak detail), karena `testsrc` terlalu sederhana: bitrate hasilnya 244 kbps di host, jauh di bawah batas, sehingga batas bitrate tidak pernah teruji. |
| `f53c8a5` chore(store): use generated PackingVideo type | Tipe tulisan tangan di `internal/app/store/packing.go` dihapus; `models.go` memakai hasil `sqlc generate` (+10 baris). Dua kali `sqlc generate` berturut-turut menghasilkan berkas identik (hash sama), dan `git status` bersih sesudah commit. |
| `00b9462` test(httpapi): exercise marketplace failure path again | `TestListCasesMarketplaceDown` memakai `newSyncEnv` (jam bisa dimajukan, panggilan daftar retur dihitung). Menegaskan: di bawah 30 dtk tidak ada percobaan sinkron; setelah 31 dtk sinkron dicoba, gagal, dan 8 kasus lama tetap tampil; permintaan berikutnya dalam masa tunggu 5 dtk tidak mencoba lagi; setelah masa tunggu dicoba sekali lagi. |

**Butir 2 susulan, hasil di host dan di container `app`** (video sintetis `testsrc2` 1080p 30 dtk, 8 Mbps):

| | Encoder | Sumber | Hasil | Resolusi | fps | Durasi | Bitrate hasil (target 1800 kbps) |
|---|---|---|---|---|---|---|---|
| Host | libopenh264 | 29.474.623 byte | 6.181.691 byte | 720x406 | 15,00 | 30,0 dtk | 1648 kbps |
| Container | libx264 | 29.982.905 byte | 6.714.724 byte | 720x406 | 15,00 | 30,0 dtk | 1791 kbps |

Di container, seluruh tes video/transcode/prepare lulus (`TestTranscodeVideoDownscalesAndPreservesDuration`, `TestTranscodeVideoAppliesRotation`, `TestPrepareVideoDoesNotFallBackForNormalSyntheticVideo`, `TestTranscodeArgsAvoidAutorotateFlag`, `TestVideoPreprocessFailureFallsBackAndIsLogged`; biner tes statis disalin ke `/tmp` container lalu dihapus). Batas 15% (2070 kbps) memberi ruang di atas `-maxrate 2000k`.

**Pemeriksaan bahwa tes benar-benar menguji.** Butir 4 susulan: dengan sementara mengubah `listCases` agar selalu menjawab 502 saat sinkron gagal, tes baru gagal pada tiga pemeriksaan; perubahan itu dikembalikan sebelum commit.

**Container `app` dibangun ulang** (`docker compose up -d --build --no-deps app`) untuk memeriksa butir 1 susulan di mode http sungguhan: `main.js` mendapat `Cache-Control: no-cache`, ETag gzip, dan 304 untuk `If-None-Match`; `index.html` dan font juga `no-cache`; `/api/capabilities` `no-store`. Di profil browser bersih, muat ulang halaman menghasilkan validasi ulang (`transferSize` 300 byte per berkas, `encodedBodySize` gzip), 0 error konsol. Profil browser yang sudah memuat build lama dengan `max-age=3600` (hanya profil uji saya di mesin ini) memakai salinan lama sampai satu jam; build itu tidak pernah dipush.

**Pengujian ulang:** `casesync`, `httpapi`, dan `platform` lulus dengan `-race`.
