# Roadmap

Only the prioritized items under "Next" are ordered. The rest is not yet ordered.

## Done: G2 end to end (dispute + evidence package PDF)

**Completed 20 Dec 2026.**

- **Evidence package PDF** (`internal/app/media`): Indonesian language, without the words "agen"/"AI"; contains a case summary, the seller-confirmed findings list (sentence + frame + timestamp + video source), dispute reason, 8-character approval code, date, and time. Deterministic for the same input (stable hash), all images re-encoded to JPEG, maximum 5 MB, served through `GET /api/cases/{id}/proof` (case-owner session, media security headers).
- **G2 approval:** the server checks the confirmed frame list (required, and each frame must come from a case finding; otherwise 422). `payload_hash` binds the dispute reason, frame list, and `pdf_sha256` (PDF content hash; the approval code is printed after the hash is calculated, using a deterministic two-pass transformation). When approved, the PDF is rebuilt from the approval contents: the file on disk cannot be swapped.
- **Send:** `returns.dispute` followed by `returns.upload_proof` to the mock, both with HMAC + idempotency key; if the second step fails, both endpoints are rolled back so a retry does not create a duplicate dispute. The case status is "Banding diproses" (dispute in progress), timeline stages 5 (two write steps) and 6 are populated, and audit plus decision history record everything.
- **Mock:** `dispute`, `upload_proof`, and `demo/set_dispute_result` with state persisted in `mock.shop_state`; won/lost results close casesync as Selesai (done) (`appeal_won`/`appeal_lost`) plus a history entry.
- **Rules:** the dispute option appears only when supporting findings exist (R2/R5/R14); otherwise only accept and partial refund are available.
- **UI:** G2 panel with a frame list (checkbox "Sudah saya periksa" (I have checked it), clickable timestamps), button enabled only after all are checked, link "Lihat paket bukti (PDF)" (View evidence package (PDF)); the "Segera" (Coming soon) label was removed for dispute, while G3 remains "Segera".

---

## Next: demo shop per session

**Problem.** All demo sessions share one shop (`shop_demo_1`, the `auth.DemoShopID` constant) and one set of cases. One visitor's decision changes another visitor's queue. This must be fixed before judges get access.

**Goal.** Each "Coba dengan toko contoh" (Try with a demo shop) creates its own shop with its own 8 sample returns. No case, approval, or history is visible across sessions.

**Ready.**
- `shop_id` exists in all tables (`sessions`, `cases`, `case_steps`, `approvals`, `audit_entries`, `uploads`, `telegram_links`) and all queries; handlers always use `session.Shop.ID`.
- The marketplace client is created per shop through `casesync.Syncer.ReturnsFor(marketplace_shop_id)`, not as one global client.
- Display numbers (R-01, R-02, ...) are calculated per shop (`shops.case_seq`); there is a two-shop test.

**Work remaining.**
- `auth.LoginDemo`: create a shop `shop_demo_<random>` with a unique `marketplace_shop_id` per session; remove the single `DemoShopID` and `Deps.MarketplaceShopID`.
- Mock: state per `shop_id` (currently one global `state.Store`, and `shop_id` in the request is ignored). Load the seed the first time that shop is called.
- Cleanup: delete the demo shop and its data (`ON DELETE CASCADE` already exists) when its session expires; limit the number of active demo shops.
- Rate-limit `POST /api/session/demo` (`429 rate_limited`, already in the contract).
- Tests: two demo sessions must not see each other's cases, approvals, or history; `make reset-demo` must still delete everything.

## Technical note: the mock and app share one DB schema

**Situation (recorded 15 Dec 2026).** The mock reads and writes the `mock` schema in the same database as the app (`mock.shop_state`). Isolation is by schema only, not by database role or separate connection. The mock uses the same `DATABASE_URL` as the app.

**Risk.** If the app gets an SQL bug that writes to `mock.*`, mock data can be damaged. Conversely, the mock has no access to app tables (it does not import `internal/app`), but if the database credential leaks, an attacker can read or modify all data.

**Work to do (after the competition).** Create separate PostgreSQL roles:
- `app_role`: read/write access to the `public` schema (app tables).
- `mock_role`: read/write access to the `mock` schema only.
Use two separate connection pools and two separate environment variables (`APP_DATABASE_URL`, `MOCK_DATABASE_URL`).

---

## Done: video analysis and mock test cases (slice 3)

- Gemini observes images/video; `GEMINI_VIDEO_MODEL` can be separate from the explanation model. Go rules still compute the suggestion and confidence.
- Buyer unboxing video and seller packing video are separated on the server, cached from evidence bytes, and Gemini files are deleted after use.
- FFmpeg extracts private frames; `GET /api/cases/{id}/media/{nama}` supports `Range` so video can seek and findings can open the relevant timestamp.
- When `DEMO_MODE=true`, test cases are first created through `POST /api/v2/demo/create_return` in the HMAC-signed mock marketplace. The app syncs the result through the normal read API; the browser never writes the case database directly.

## After that (not yet ordered)

- Verify the mock shape against `docs/shopee-returns-reference.md` (waiting for the product owner), then update `docs/MOCK_API.md`.
- G3 through HTTP and an `accept_offer` call to the mock; G1 and G2 are done.
- Google OAuth, shop connection, Telegram notifications, and deadline scheduler.
- Return state machine and webhook in the mock.
