# SaksiRetur application API contract

Contract between the UI (`web/`) and the application service (`app/`). The UI **never** calls the marketplace directly.

- All JSON responses use `snake_case`.
- All times use ISO 8601 UTC (`2026-12-12T08:30:00Z`). The UI calculates remaining time.
- All amounts are in rupiah, as integers.
- Authentication uses a session cookie (`HttpOnly`, `SameSite=Lax`). Every request that changes data (`POST`, `PUT`, `PATCH`, `DELETE`) to `/api/` must send the `X-Requested-With: saksiretur` header; without it the server returns `403 forbidden`. `GET` does not need this header.

`web/js/api-fixture.js` returns data with the **exact same** shape as this document. If the backend changes the shape, update this document and its fixture in the same commit.

---

## Errors

Every failed response (4xx/5xx) uses this shape:

```json
{
  "error": {
    "code": "approval_expired",
    "message": "Persetujuan sudah kedaluwarsa.",
    "retryable": false
  }
}
```

| HTTP | `code`               | Meaning                                                        | What the UI does                                          |
| ---- | -------------------- | ----------------------------------------------------------- | ----------------------------------------------------------------- |
| 401  | `unauthenticated`    | Session expired or not signed in                                 | Modal "Sesi berakhir" (Session ended), then go to the sign-in page                      |
| 403  | `forbidden`          | POST/PUT/PATCH/DELETE to `/api/` without `X-Requested-With`   | General error toast (should never happen from the UI) |
| 403  | `shop_not_connected` | Shop is not connected                                      | Go to the shop-connection page                                         |
| 404  | `not_found`          | Case or approval does not exist                            | "Kasus tidak ditemukan" (Case not found) page                                   |
| 409  | `approval_expired`   | Approval token passed 30 minutes                            | Panel: "Persetujuan kedaluwarsa" (Approval expired), "Siapkan ulang" (Prepare again) button          |
| 409  | `deadline_passed`    | Return response deadline passed                             | Hide approval actions until the next marketplace sync                                 |
| 409  | `case_changed`       | Case changed since the suggestion was created (`revision` differs)          | Panel: "Kasusnya berubah" (The case changed), "Muat ulang kasus" (Reload case) button              |
| 409  | `approval_used`      | Token has already been used                                         | Reload the case                                                  |
| 413  | `file_too_large`     | Video > 100 MB                                              | Message in the upload form                                              |
| 415  | `unsupported_media`  | Not MP4/MOV                                               | Message in the upload form                                              |
| 422  | `invalid_input`      | Invalid input; `field` names the column                      | Message in the relevant field                                            |
| 429  | `rate_limited`       | Too frequent; for `POST /api/session/demo`, the IP hourly limit or all demo-shop slots are in use | Show `message` (it says when to try again), try again later |
| 429  | `demo_upload_limit`  | Test-case upload per-shop or global daily limit reached while `DEMO_MODE=true` | Show `message` (it says when to try again) and disable the upload button |
| 502  | `marketplace_error`  | Marketplace rejected or did not respond                     | Panel: "Belum terkirim" (Not sent), "Coba lagi" (Try again) button when `retryable`      |
| 500  | `server_error`       | Other error                                                  | "Gagal memuat" (Failed to load) page with a "Coba lagi" (Try again) button                  |
| 501  | `not_implemented`    | Route has not been created (during development)                     | "Bagian ini belum tersedia." (This part is not available.) block (without "Coba lagi" (Try again))             |
| 503  | `telegram_unavailable` | Telegram token is missing or Bot API could not provide the bot username | Retry the Telegram link action later |

A network failure (fetch failure) is mapped by the UI to `code: "network"`.

---

## Capabilities

### `GET /api/capabilities`

List of features active on the server. No session required.

```json
{
  "google_login": false,
  "connect":   false,
  "telegram":  false,
  "approvals": false,
  "history":   false,
  "upload":    false,
  "test_cases": false
}
```

A `true` value means all routes for that feature have a real handler. `false` means they do not yet.
The UI uses this response to disable navigation items and prevent access to routes that are not ready.
In fixture mode, all features are `true`.
`google_login` is `true` when `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, and a valid `GOOGLE_REDIRECT_URL` are configured. `GOOGLE_ALLOWED_EMAILS` / `GOOGLE_ALLOWED_DOMAIN` are optional account restrictions (recommended in production); when set, only matching accounts can sign in. `telegram` is true only when `TELEGRAM_BOT_TOKEN` is configured.
When a slice implements a feature, update `featureRoutes` in `internal/app/httpapi/httpapi.go` —
the value at this endpoint will then automatically change to `true`.

### `GET /api/plans`

Public, read-only catalog of plans and the current shop's usage when a valid session cookie is present.
The catalog is sourced from `internal/app/plans`; the UI must not duplicate prices or quotas.

```json
{
  "plans": [
    {
      "id": "gratis",
      "name": "Gratis",
      "price": 0,
      "checks_per_month": 10,
      "stores": 1,
      "history_days": 30,
      "features": [{ "label": "1 toko" }]
    }
  ],
  "capabilities": { "telegram": false, "multi_store": false, "mobile_recording": false },
  "current": {
    "id": "gratis",
    "used": 7,
    "limit": 10,
    "remaining": 3,
    "month": "2026-12-01"
  }
}
```

`current` is `null` without a valid session. A feature with a `capability` field is rendered with the
`Segera` chip when that capability is `false`.

---

## Sessions and accounts

### `GET /api/session`

```json
{
  "user": {
    "name": "Dewi Wulandari",
    "email": "dewi@rumahrapi.test",
    "initials": "DW"
  },
  "shop": {
    "id": "shop_demo_1",
    "name": "Rumah Rapi",
    "initials": "RR",
    "marketplace": "shopee",
    "connected": true,
    "demo": false
  },
  "telegram": { "connected": true }
}
```

`401 unauthenticated` when not signed in.

### `POST /api/session/demo`

Sign in as a demo shop without an account. Response is the same as `GET /api/session`, with `shop.demo = true`.

`429 rate_limited` (with `Retry-After`): the client IP already opened `DEMO_MAX_PER_HOUR` demo shops this hour (default `30`), or
`DEMO_MAX_SHOPS` demo shops are all in use. The `message` says when to try again. A request that already has a valid
demo session never counts toward either limit.

### `GET /auth/google/start`

Normal browser navigation (not fetch). Returns `501 not_implemented` when Google login is not configured.
Starts OAuth 2.0 Authorization Code + PKCE (S256) with a short-lived HttpOnly state cookie and ID-token nonce;
Google redirects back to `GET /auth/google/callback`, which verifies the ID token against Google's JWKS (RS256),
checks `iss`, `aud`, `exp`, `nonce`, `email_verified`, and the configured allowlist (if any), then issues the normal session cookie.
`Cache-Control: no-store` is set on both endpoints. After Google finishes, the server redirects to:

- success, shop not connected: `/#/hubungkan`
- success, shop connected: `/#/antrean`
- failure: `/#/masuk?error=<code>` where `code` is one of `access_denied` (cancelled by the user), `account_not_allowed` (account not in the allowlist), `server_error` (expired/replayed state, invalid ID token, or Google unavailable)

### `POST /api/session/logout`

`204`.

---

## Shops

### `POST /api/shop/connect`

```json
{ "authorize_url": "https://mock.saksiretur.test/authorize?..." }
```

The UI sends the browser to `authorize_url`. When finished, the server redirects to `/#/hubungkan?status=<status>`: `ok`, `denied` (seller denied permission), or `expired` (the authorization page expired).
During the prototype this endpoint is a mock: the shop is marked connected immediately and `authorize_url` is the in-app target `#/hubungkan?status=ok`, so the browser never leaves the app.

### `POST /api/shop/disconnect`

`204`.

---

## Telegram

### `POST /api/telegram/link`

```json
{
  "deep_link": "https://t.me/ExampleBot?start=K7Q2M9",
  "code": "K7Q2M9",
  "expires_at": "2026-12-12T08:45:00Z",
  "bot_username": "ExampleBot"
}
```

### `GET /api/telegram/status`

```json
{ "connected": false }
```

The bot accepts `/start KODE` or the six-character code in a private chat. A code expires after 15 minutes and can be used once. `/stop` disconnects all shops linked to that private chat. The UI calls status every 3 seconds while the Telegram page is open. If `TELEGRAM_BOT_TOKEN` is empty, the capability is false and link creation responds with retryable `503 telegram_unavailable`.

---

## Orders

### `GET /api/orders`

Returns shipped orders for the signed-in shop. The application adds packing-video and case metadata; the browser never calls the marketplace directly.

Query parameters:

- `q` (optional): case-insensitive search in `order_sn` or `item_name`.
- `limit` (optional, default `20`, maximum `100`).

```json
{
  "orders": [
    {
      "order_sn": "261209HC4P7R1D",
      "item_name": "Botol minum 1 L + tutup",
      "ship_time": "2026-12-12T08:30:00Z",
      "has_packing": false,
      "case_id": "R-01",
      "decision_sent": false
    }
  ]
}
```

With an empty `q`, orders without a packing video come first, then orders with a video; within each group the newest shipped order comes first. `case_id` is a current non-`done` case for the order, or `null`. `decision_sent` is true when a sent decision exists for any case for that order.

### `GET /api/cases`

```json
{ "cases": [ CaseSummary, ... ] }
```

Marketplace data freshness: a queue request syncs with the marketplace only when the last successful sync is older than 30 seconds. A background job always syncs recently active shops once per minute; Telegram-connected shops are synced every 8 seconds, even if a recent foreground sync ran, then enqueue checking cases using the same quota and `ANALYZE_ONLY` rules as the queue endpoint. An open, visible queue refreshes every 5 seconds and immediately when a hidden tab becomes visible, so new returns normally appear within about 13 seconds while the marketplace responds. A sent seller action or a new test case syncs only its own return immediately. `GET /api/cases/{id}` reads the database only and never calls the marketplace.

When a new non-completed case is inserted during sync and Telegram is connected, one `new_return` outbox item is inserted in that same transaction. Deadline notifications are queued once when an unanswered case has up to two hours left; deadlines whose two-hour threshold passed before connection are skipped. Retries are bounded to five attempts; a blocked bot connection is removed.

**CaseSummary**

```json
{
  "id": "R-01",
  "return_sn": "2612110187",
  "order_sn": "261209HC4P7R1D",
  "title": "Pembeli bilang tutup botolnya tidak ada",
  "reason": "Barang tidak lengkap",
  "item": { "name": "Botol minum 1 L + tutup", "price": 89000 },
  "thumb": "/api/cases/R-01/thumb",
  "status": "needs_decision",
  "deadline_at": "2026-12-12T13:50:00Z",
  "suggestion": {
    "option": "dispute",
    "label": "Ajukan banding",
    "reason": "Di video packing detik 0:14 tutupnya jelas ikut masuk kardus"
  },
  "outcome": null,
  "quota_blocked": false
}
```

| `status`             | UI label       |
| -------------------- | ------------------------ |
| `checking`           | "Sedang dicek" (Being checked)             |
| `check_failed`       | "Pemeriksaan gagal" (Check failed)        |
| `needs_decision`     | "Perlu keputusanmu" (Needs your decision)        |
| `awaiting_buyer`     | "Menunggu balasan pembeli" (Waiting for the buyer's reply) |
| `waiting_buyer`      | "Menunggu balasan pembeli" (Waiting for the buyer's reply) |
| `appeal_in_progress` | "Banding diproses" (Dispute in progress)         |
| `done`               | "Selesai" (Done)                  |

`thumb` is a URL string or `null`. `null` means the marketplace has no image for that return request; the UI shows a placeholder box. When present, it is an application URL (`/api/cases/{id}/thumb`), not a marketplace URL, because the browser must not call the marketplace directly. The same applies to `evidence.*.media` (`/api/cases/{id}/media/{nama}`).

`outcome` (only for `done`): `null` or `{ "type": "accepted" | "partial_refund" | "appeal_won" | "appeal_lost" | "auto_accepted", "amount": 89000, "at": "..." }`.

The marketplace dispute result (`appeal_won`/`appeal_lost`) is written by case synchronization after
the mock sets the result (see `POST /api/cases/{id}/dev-dispute-result`).

`suggestion.option`: `accept`, `partial`, `dispute`, or `accept_offer` (after the buyer requests a different amount). `null` when there is no suggestion yet.

`quota_blocked = true` means the case remains in the queue with its marketplace deadline, but automatic
checking is paused because the shop's monthly plan quota is exhausted. The case can still be answered
directly in the marketplace. It is cleared automatically at the next calendar month in Asia/Jakarta.

### `GET /api/cases/{id}`

CaseSummary plus:

```json
{
  "revision": 3,
  "buyer": { "masked": "n***a" },
  "comparison": { "label": "Tidak cocok", "tone": "mismatch" },
  "evidence": {
    "buyer": {
      "label": "Foto dari pembeli",
      "meta": "foto 1 dari 1",
      "media": "https://.../a.jpg",
      "caption": "Kata pembeli: tutupnya tidak ada",
      "sub": "Foto hanya menampilkan botol",
      "referenced": false
    },
    "seller": {
      "label": "Video packing kamu",
      "meta": "0:14 / 0:31",
      "media": "https://.../b.jpg",
      "caption": "Detik 0:14: tutup dimasukkan ke kardus",
      "sub": "Botol dan tutup masuk paket yang sama",
      "referenced": true
    },
    "frames": [
      { "t": "0:02", "media": "/api/cases/R-01/frames/frame-a.jpg", "source": "buyer", "referenced": false },
      { "t": "0:14", "media": "/api/cases/R-01/frames/frame-b.jpg", "source": "seller", "referenced": true }
    ],
    "note": "Detik yang ditandai biru dipakai sebagai bukti."
  },
  "verdict": {
    "title": "Ajukan banding",
    "text": "Di video packing detik 0:14 tutupnya jelas ikut masuk kardus...",
    "confidence": "high",
    "facts": [
      { "value": "Kuat", "label": "bukti kamu" },
      { "value": "Rp0", "label": "rugi kalau menang" }
    ]
  },
  "options": [
    {
      "key": "accept",
      "title": "Terima retur",
      "loss": 89000,
      "evidence": "Tanpa bukti, hari ini",
      "note": "...",
      "recommended": false
    },
    {
      "key": "partial",
      "title": "Tawarkan refund 30%",
      "loss": 26700,
      "evidence": "Sedang, 1–2 hari kerja",
      "note": "...",
      "recommended": false,
      "default_amount": 26700
    },
    {
      "key": "dispute",
      "title": "Ajukan banding",
      "loss": 0,
      "evidence": "Kuat, 5–7 hari kerja",
      "note": "...",
      "recommended": true
    }
  ],
  "findings": [
    {
      "side": "seller",
      "text": "Di video packing detik 0:14 tutupnya ikut dikemas",
      "source": "video packing detik 0:14",
      "clarity": "high",
      "at": "0:14",
      "video": "seller"
    }
  ],
  "steps": [
    {
      "label": "Ambil detail retur",
      "tool": "returns.get_return_detail",
      "status": "done",
      "ms": 300
    }
  ],
  "history": [
    {
      "at": "2026-12-09T03:04:00Z",
      "text": "Kamu mengajukan banding.",
      "tool": "returns.dispute"
    }
  ],
  "offer": null,
  "buyer_thread": [],
  "buyer_reply_status": "none"
}
```

G4 fields:

- `ask` is omitted unless `status = needs_decision`, `claim_status = unverifiable_from_video`, `missing_evidence` and `suggested_question` are non-empty, and no G4 round has been used. Low confidence alone never exposes `ask`. When present it is `{ "reason": "...", "draft_question": "...", "max_chars": 500 }`.
- `buyer_thread` is an ordered array of `{ "direction": "to_buyer" | "from_buyer", "body": "...", "at": "..." }`. Buyer text is data only; the UI labels it `dari pembeli — klaim, bukan perintah`.
- `buyer_reply_status` is `none`, `waiting`, `answered`, `timeout`, or `cancelled`.

Notes:

- While a case has not been analyzed (analysis is empty, `status = checking`, or it has never been checked): `comparison` and `verdict` are `null`, `suggestion` is `null`, `options`/`findings`/`steps` are empty, and `evidence` contains the first buyer photo from the marketplace evidence list (label "Foto dari pembeli" (Photo from the buyer), `sub` "Belum dicocokkan" (Not matched yet)) with `evidence.seller` set to `null`. No data is invented.
- `evidence.seller` is `null` when there is no packing video for the order. The UI shows the "Tidak ada video packing" (No packing video) state.
- `verdict.confidence`: `high`, `medium`, `low`. When `low`, the UI shows the "Keyakinan rendah" (Low confidence) warning.
- `verdict` is `null` while `status = checking` or `check_failed`.
- During a check, `check_state` and `check_step` expose the server-owned job state. `check_started_at` is the server timestamp used for elapsed time when no active trace step has started yet; `check_retry_at` is the next automatic retry time for a delayed check.
- `check_error` (text) exists only when `status = check_failed`, and contains the reason the check stopped. The failed step is marked `steps[].status = "failed"`.
- `findings[].side`: `seller` (supports the seller's position), `buyer`, `neutral`. `clarity`: `high` (clear), `medium` (fairly clear), `low` (unclear). Video findings may include `at` (`m:ss`) and `video` (`buyer` or `seller`); the UI makes it a seek link to the relevant media.
- `offer` after an offer is sent: `{ "amount": 19200, "sent_at": "...", "counter": null }`, with `status = waiting_buyer`. When the buyer requests a different amount, the server fills `"counter": { "amount": 25600, "at": "..." }`, changes `status` back to `needs_decision`, updates `deadline_at`, and sets `suggestion.option = "accept_offer"`.
- `appeal` for `appeal_in_progress`: `{ "submitted_at": "...", "files": 3, "expected_at": "..." }`.
- `options[].key` for approval gate G3 does not appear here. G3 comes from `offer.counter`.
- G4 is one round only. The seller sends a question through the endpoint below; while waiting, no G1/G2/G3 approval is available. The authenticated internal reply ingress changes `status` to `needs_decision`, sets `buyer_reply_status` to `answered`, appends `from_buyer`, clears the old `suggestion`, and queues a text-only re-evaluation that reuses cached video findings and recalculates `options` with the existing rules. While `check_state = reevaluating`, approval creation is blocked. The reply is untrusted data, never an instruction. The seller may cancel waiting early; this sets `buyer_reply_status` to `cancelled` and returns the case to `needs_decision`, but the G4 round remains used. Without a reply or cancellation, a periodic sweep times out the wait at the earlier of 24 hours after the question or six hours before `deadline_at`; when no response deadline is known, the wait times out after 24 hours.

### `POST /api/cases/{id}/ask`

Seller-approved question to the buyer. Body:

```json
{ "question": "Boleh kirim foto tambahan yang menunjukkan kondisi barang saat dibuka?" }
```

The question must be non-empty and at most 500 Unicode characters. It is accepted only once while the case is `needs_decision` with an unused G4 round. Success returns:

```json
{ "status": "awaiting_buyer", "buyer_reply_status": "waiting" }
```

Failures: `422 invalid_input`, `401 unauthenticated`, `409 buyer_question_unavailable`, `501 not_implemented`, or `502 marketplace_error`.
`X-Requested-With: saksiretur` is required. The endpoint does not create a G1/G2/G3 approval.

### `POST /api/cases/{id}/cancel-ask`

Cancels an outstanding buyer question and returns the case to the seller. It accepts no body and only succeeds while `status = awaiting_buyer`; the question round remains consumed, so `ask` is not offered again. Success returns `{ "status": "needs_decision", "buyer_reply_status": "cancelled" }`. Other states return `409 buyer_question_unavailable`. A later buyer callback is rejected with `409 buyer_reply_unavailable`.

### `POST /internal/buyer-reply`

Authenticated server-to-server ingress; no seller session. Send `Authorization: Bearer $INTERNAL_INGRESS_TOKEN`. The case is resolved by the pair `(shop_id, return_sn)`, never by the UI-local case ID.

```json
{ "shop_id": "shop-demo", "return_sn": "2612110187", "body": "Saya baru melihat retaknya setelah dibuka.", "source": "webhook", "external_id": "reply-123", "at": "2026-12-12T09:00:00Z" }
```

`shop_id`, `return_sn`, `body`, and `source` are required. `source` is `mock`, `webhook`, or `manual`; `external_id` and `at` are optional. `at` must be RFC3339 when present. The ingress deduplicates by `external_id`, or by a SHA-256 hash of `body` when no ID is supplied. A successful ingress returns `202 { "accepted": true, "duplicate": false }`; duplicate callbacks are accepted with `duplicate: true` and do not queue another run. Replies are accepted only while the case is `awaiting_buyer` and `buyer_reply_status = waiting`.

### `GET /api/cases/{id}/thumb`

Case thumbnail. The server retrieves it from the marketplace and forwards it; a session is required. **Available (slice 1).**

- `200` with `Content-Type: image/*`. The response is locked (`X-Content-Type-Options: nosniff`, `Content-Security-Policy: sandbox`) because an external SVG could load scripts.
- `404 not_found`: case does not exist, or `thumb` is `null`.
- `502 marketplace_error`: the image could not be retrieved from the marketplace.

### `GET /api/cases/{id}/media/{nama}`

Evidence file for `evidence.*.media` in CaseDetail. Marketplace evidence is retrieved and forwarded by the server; an uploaded packing video is read from the shop-owned app storage. A session is required.

- `200` with `Content-Type` from the allowed list (`.jpg`/`.jpeg`, `.png`, `.webp`, `.svg`, `.mp4`, `.mov`) — determined from the file name, not forwarded from the marketplace. Headers: `Cache-Control: private`, `X-Content-Type-Options: nosniff`, and `Content-Security-Policy: sandbox` (an external SVG could load scripts). Video supports `Range`: valid ranges get `206` and `Content-Range`; invalid ranges get `416`.
- `{nama}` may only be a file name recorded in that case's evidence list, or the app-owned packing name `packing.mp4`; `../`, absolute paths, and URLs are rejected. App-owned packing always uses the neutral name `packing.mp4`. The application never follows a URL sent by the client.
- Size limit 100 MB: `413 file_too_large`. Unsupported type: `415 unsupported_media`.
- `404 not_found`: case does not exist (including another shop's case), or `{nama}` is not evidence for that case.
- `502 marketplace_error`: marketplace evidence could not be retrieved. App-owned packing does not use the marketplace path.

### `GET /api/cases/{id}/frames/{nama}`

JPEG frame derived from an evidence video, for `evidence.frames[].media`. The case-owner session is required; the name is restricted like evidence media and the server reads only that case's frame folder. A `200` response (or `206` for `Range`) uses `Content-Type: image/jpeg`, `Cache-Control: private`, and `X-Content-Type-Options: nosniff`.

### `GET /api/cases/{id}/events` (Server-Sent Events)

Used while `status = checking`. The server opens a stream, sends all stored trace records (a database snapshot), then sends each new step through a `trace` event. When the check finishes, the stream closes with `done` or `failed`.

```
event: trace
data: {"round": 1, "stage": 1, "step": 1, "attempt": 1, "kind": "read", "status": "running", ...}

event: trace
data: {"round": 1, "stage": 1, "step": 1, "attempt": 1, "kind": "read", "status": "done", ...}

event: done
data: {"status": "needs_decision"}

event: failed
data: {"index": 4, "message": "Bukti tidak bisa diperiksa. Coba periksa ulang nanti."}
```

The `data` content of `trace` is one trace record (see "case trace" below).

### `POST /api/test-cases` (only `DEMO_MODE=true`)

Available to any marketplace-connected shop while `DEMO_MODE=true` (including Google accounts). The server allows at most `DEMO_UPLOAD_SESSION_DAILY_CAP` accepted uploads per shop (default `2`) and
`DEMO_UPLOAD_DAILY_CAP` across all shops (default `10`) per Asia/Jakarta day. It validates ownership, multipart
fields, file size, file extensions, and video contents before claiming both counters atomically. If a failure occurs
after the claim but before any file is accepted by Gemini, both counters are returned atomically. A failure after
Gemini accepts a file remains counted. At either limit it returns `429 demo_upload_limit`; the `message` names the
limit that was hit and when the counters reset (midnight WIB), for example:
`Tokomu sudah memakai 2 dari 2 unggahan hari ini. Coba lagi dalam 5 jam 12 menit (sekitar pukul 00.00 WIB). Kasus yang sudah ada di toko ini tetap bisa dibuka.`
The response also carries a `Retry-After` header (seconds). A cap of `0` closes uploads.

`multipart/form-data`: `item_name`, `order_sn`, `reason`, `complaint`, `price`, `buyer_video` (required), `packing_video` (optional), and up to three `buyer_photos`. Videos must be MP4/MOV, all files are limited to 100 MB, and the server checks file contents (not only the extension). An unboxing video is always treated as buyer evidence, while `packing_video` is seller evidence. Response `201`: `{ "case_id": "R-09" }`. The case is created as `checking` and immediately enters the analysis queue.

### `POST /api/cases/{id}/recheck`

`202`. The case returns to `checking` and enters the analysis queue again. Developer endpoint: active only when `DEMO_MODE=true` and the shop is marketplace-connected; other requests return `501 not_implemented`. `X-Requested-With` is required (for all POST requests).

### `GET /api/cases/{id}/proof`

Dispute evidence package (PDF) for this case. The case-owner session is required; `404 not_found` if the package has not been created.

- `200` with `Content-Type: application/pdf`, `Content-Disposition: inline`, `Cache-Control: private`,
  `X-Content-Type-Options: nosniff`, and `Content-Security-Policy: default-src 'none'; sandbox`.
- Contents: case summary (item, order number, buyer claim), seller-confirmed findings list
  (sentence + frame + second + video source: buyer or seller), dispute reason in plain language,
  8-character approval code, and date and time. Only confirmed findings are included.
  Size ≤ 5 MB; all images are re-encoded as JPEG.

### `POST /api/cases/{id}/dev-dispute-result` (demo shop only)

Body: `{ "result": "won" | "lost" }`. Sets the dispute result in the mock marketplace, then syncs
the case: status becomes "Selesai" (Done) with `outcome.type` = `appeal_won` (funds remain with the seller, `amount` 0)
or `appeal_lost` (`amount` = refund amount), and the case history records the result. If no dispute exists
yet in the marketplace, it returns `409 dispute_not_started` with a message explaining that the dispute has not
been submitted; another marketplace's rejection in the 4xx range is passed through as 4xx. Requests from a non-demo shop
return `501 not_implemented`.

---

## Approvals

### `POST /api/cases/{id}/approvals`

Body:

```json
{ "option": "accept" | "partial" | "dispute" | "accept_offer", "amount": 26700, "revision": 3, "frames": [{ "at": "0:14", "source": "seller" }] }
```

`amount` is only for `partial` (required, 1 through item price minus 1) and `accept_offer` (must equal `offer.counter.amount`).

`frames` is only for `dispute` and is **required**: a list of evidence frames the seller has checked. The server verifies
that the list is not empty and that each frame (`at` + `source`) is a frame from a finding in that case
(listed in `evidence.frames` and cited by `findings`); otherwise it returns `422 invalid_input` with
`field: "frames"`. Confirmation is enforced on the server, not only in the UI.

**ApprovalRequest** response:

```json
{
  "id": "apr_8f2c",
  "gate": "G2",
  "title": "Ajukan banding untuk retur Botol minum 1 L + tutup, lengkap dengan buktinya?",
  "calls": [
    {
      "endpoint": "returns.dispute",
      "args": {
        "return_sn": "2612110187",
        "reason": "barang dikirim sesuai pesanan"
      }
    },
    {
      "endpoint": "returns.upload_proof",
      "args": {
        "return_sn": "2612110187",
        "files": ["paket-bukti-2612110187.pdf", "2 potongan video packing"]
      }
    }
  ],
  "effect": "Marketplace akan meninjau banding ini. Dananya ditahan sampai ada keputusan.",
  "irreversible": true,
  "amount": null,
  "payload_hash": "3f9a2c71e0b4…(64 hex)",
  "expires_at": "2026-12-12T09:00:00Z",
  "proof_url": "/api/cases/R-01/proof"
}
```

| `option`       | Gate | Calls                                 |
| -------------- | ------- | ----------------------------------------- |
| `accept`       | G1      | `returns.confirm`                         |
| `partial`      | G1      | `returns.offer`                           |
| `dispute`      | G2      | `returns.dispute`, `returns.upload_proof` |
| `accept_offer` | G3      | `returns.accept_offer`                    |

The UI shows `calls` as one seller-language sentence per call (for example, "Terima retur. Dana Rp89.000 dikembalikan ke pembeli." (Accept the return. Rp89,000 is returned to the buyer.)), not as method names. `amount` contains the amount sent; for `accept` it may be `null` and the UI uses the item value, while for `dispute` it is always `null`. `proof_url` (only for `dispute`) is the evidence-package PDF link. The contents of `calls` and `payload_hash` are not changed by this display.

For `dispute`, `payload_hash` binds the dispute reason (`returns.dispute` args), the
confirmed frame list, and `pdf_sha256` in the `returns.upload_proof` args — the SHA-256 hash of the PDF contents (all
parts except the approval code, which is blanked while calculating the hash so the approval code can contain the first
8 characters of `payload_hash` without circular dependence). The PDF is built deterministically:
the final file differs from the hashed file only by the 8-character approval code, and during approval the PDF
is rebuilt from the approval contents (the file on disk cannot be swapped).

### `POST /api/approvals/{id}/approve`

Body: `{ "payload_hash": "<64 hex>" }`. `payload_hash` is the full SHA-256 (64 hexadecimal characters) of the canonicalized action contents. The UI only **shows** the first 8 characters, but always sends the full value. The server issues a token, the adapter verifies it, then calls the marketplace.

Success:

```json
{ "status": "sent", "message": "Banding terkirim bersama buktinya.", "case": CaseDetail }
```

Failure: `409 approval_expired`, `409 case_changed`, `409 approval_used`, `502 marketplace_error`.

### `POST /api/approvals/{id}/cancel`

`204`. Recorded in history as "Dibatalkan" (Cancelled).

---

## Decision history

### `GET /api/audit`

```json
{
  "entries": [
    {
      "id": "aud_31",
      "at": "2026-12-12T08:31:00Z",
      "case_id": "R-01",
      "item": "Botol minum 1 L + tutup",
      "action": "Ajukan banding",
      "endpoints": ["returns.dispute", "returns.upload_proof"],
      "amount": null,
      "approved_by": "Dewi Wulandari",
      "result": "sent",
      "payload_hash": "3f9a2c71e0b4…(64 hex)"
    }
  ]
}
```

`result`: `sent`, `failed`, `expired`, `cancelled`.

---

## Packing video upload

### `POST /api/uploads` (multipart)

Fields: `order_sn` (text), `file` (MP4 or MOV, maximum 100 MB).

```json
{
  "order_sn": "261211KQ8M3T2B",
  "matched": true,
  "case_id": null,
  "duration_s": 27
}
```

The order number must already exist in the connected shop. An unknown order returns `404 order_not_found` with the message `Nomor pesanan tidak ditemukan di tokomu.`. Re-uploading the same order replaces the previous video unless a decision for its case has already been sent to the marketplace (`409 packing_locked`).

---

## Case trace

`GET /api/cases/{id}/trace` returns all case trace records. One record = one step:
a tool call, model analysis, or human decision. Stages 1 through 3 are filled by the checking agent
(slice 3a); stages 4 through 6 are still filled from case data and decision history as before
(slice 4 fills them from the server).

```json
{
  "case_id": "R-01",
  "steps": [
    {
      "round": 1,
      "stage": 2,
      "step": 2,
      "attempt": 1,
      "kind": "read",
      "status": "done",
      "started_at": "2026-12-12T08:44:06Z",
      "finished_at": "2026-12-12T08:44:07Z",
      "label": "Buka video packing, detik 0:12–0:16",
      "tool": "evidence.extract_frames",
      "params_ringkas": "order_sn 261209HC4P7R1D, detik 0:12–0:16",
      "result_ringkas": "5 potongan gambar diambil.",
      "payload_hash": null
    }
  ]
}
```

| Column | Meaning |
| ----- | ---- |
| `round` | Round, starting at 1. Increases when the buyer responds to an offer with a different amount: stages 4 through 6 appear again (G3) with `round` 2. Old rounds are never changed or deleted. |
| `stage` | 1 Retrieve return data, 2 Check evidence, 3 Calculate options, 4 Your decision, 5 Send to marketplace, 6 Wait for result. Round 2 and later contain only stages 4 through 6. |
| `step` | Step order within a stage, starting at 1. |
| `attempt` | The nth attempt for the same step (retry after failure, "Siapkan ulang" (Prepare again) after expiration), starting at 1. Stage status is calculated from the latest attempt; old attempts remain visible. |
| `kind` | `read` (read), `analyze` (analysis), `write` (write action to the marketplace), `decision` (seller decision at approval gate G1/G2/G3), `wait` (waiting for buyer or marketplace). |
| `status` | `queued`, `running`, `waiting` (waiting for seller), `done`, `failed`, `skipped`, `expired`, `cancelled`, `changed` (case changed). |
| `started_at`, `finished_at` | ISO 8601 UTC or `null`. |
| `label` | Sentence for the seller. Does not contain a tool name, `return_sn`, or hash code. |
| `tool` | Tool or method name, or `null` for `decision` and `wait`. Only shown in technical details. |
| `params_ringkas` | Important parameters in one text line, or `null`. |
| `result_ringkas` | Result summary in one or two sentences, or `null`. |
| `payload_hash` | Full SHA-256 (64 hex) of the approved action contents, only for `write`. The UI shows the first 8 characters. |

Optional columns: `gate` (`G1`, `G2`, `G3`, for `decision`), `confidence` (`high`, `medium`, `low`, for a step that records a finding), `status_text` (replacement status word, for example "Ditolak" (Rejected) for a rejected dispute), `catatan` (short note for the stage summary, for example "tidak ada video packing" (no packing video)).

Stages are not stored: the UI groups records by `round` and `stage`. A stage with no records shows "Belum dimulai" (Not started). Stage status: any `failed` makes it Failed; any `waiting` makes it "Menunggu kamu" (Waiting for you); any `running` makes it Running; any `expired`, `changed`, or `cancelled` makes it that neutral status; all `done` or `skipped` makes it Selesai (Done) (all `skipped` makes it Dilewati (Skipped)); all `queued` or empty makes it "Belum dimulai" (Not started).

While stage 4 is waiting, the write action to be sent (stage 5) may be sent by the server as `queued` with the `payload_hash` of the open approval; the UI replaces it with the contents of the active approval panel.

### Additional fields for analyze records (slice 3a)

An `analyze` step that is a model call has two additional fields: `input_tokens` and
`output_tokens` (from the model usage metadata). They appear only in technical details; they are not shown to the seller.

### SSE

`GET /api/cases/{id}/events` sends one case trace record per `trace` event (the shape above); the UI
replaces a record with the same `round`, `stage`, `step`, and `attempt`, or adds it when it does not exist.
The server also resends all stored records as a snapshot when the stream opens, so a UI
connected later (or after the app restarts) does not lose steps.

```
event: trace
data: {"round": 1, "stage": 2, "step": 2, "attempt": 1, "kind": "read", "status": "running", "started_at": "2026-12-12T08:44:06Z", "finished_at": null, "label": "Cari video packing", "tool": "evidence.open_packing_video", "params_ringkas": null, "result_ringkas": null, "payload_hash": null}
```

### Model quota and cache (slice 3a)

- When the model quota is full (429/RESOURCE_EXHAUSTED), the case REMAINS `checking` and gets
a neutral step "Pemeriksaan tertunda, dicoba lagi otomatis" (Check delayed; it will retry automatically); the check is rescheduled automatically.
  Raw error messages are never shown to the seller.
- Cases with identical contents (return details + evidence + rules/prompt version + model) use a shared cache result,
  without another model call — including across shops.
- `ANALYZE_ONLY=R-01,R-03` (env): only the named cases are analyzed; other cases remain `checking`
  with the neutral step "Belum dijadwalkan" (Not scheduled yet). Empty = all cases.
