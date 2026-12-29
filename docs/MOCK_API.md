# Mock API

The mock marketplace (`cmd/mock`, `:8081`) is modeled after the public Shopee Returns API v2 format (field names have not been verified). This is not a compatibility claim. The `internal/mock/...` package must not import `internal/app/...` (enforced by `internal/mock/boundary_test.go`).

**Status: response shapes are still guesses.** All field names, error codes, and enum values below are based on memory of Shopee Open Platform v2 and must be checked against the official documentation before a compatibility claim is made. See the "Still guesses" section.

## Signing

All `/api/v2/...` endpoints use the `partner_id`, `timestamp` (Unix seconds, tolerance ±5 minutes), and `sign` query parameters, plus optional `shop_id` and `access_token`.

```
sign = hex( HMAC-SHA256( key = MARKETPLACE_PARTNER_KEY,
                         pesan = partner_id + api_path + timestamp + access_token + shop_id ) )
```

Empty `access_token` and `shop_id` values are not included in the message. An empty key is never valid. The mock deliberately does not check the `access_token`/`shop_id` values.

## Envelope

```json
{ "error": "", "message": "", "request_id": "9f2c...", "response": { ... } }
```

On failure, `response` is absent and `error` is populated. `400 error_param` means a parameter is missing or invalid; `403 error_sign` means the signature, partner, or timestamp is invalid.

## Endpoints

| Endpoint | Parameters | `response` |
|---|---|---|
| `GET /api/v2/returns/get_return_list` | `page_no` (starts at 0), `page_size` (1–100, default 20) | `{ "more": bool, "return": [Return] }` |
| `GET /api/v2/returns/get_return_detail` | `return_sn` | `ReturnDetail` = `Return` plus `evidence` |
| `GET /api/v2/returns/get_evidence_file` | `return_sn`, `name` | evidence file contents (not JSON); 404 `error_not_found` if `name` is not evidence for that return |
| `POST /api/v2/returns/ask` | `shop_id`, `return_sn`, `question`, `idempotency_key` in body; marketplace `shop_id` in signed query | records one question and asynchronously posts a synthetic reply to `APP_INTERNAL_URL/internal/buyer-reply` using `INTERNAL_INGRESS_TOKEN` |
| `POST /api/v2/demo/create_return` | Only when mock `DEMO_MODE=true`; multipart `item_name`, `order_sn`, `reason`, `complaint`, `price`, `buyer_video`; optional `packing_video`, up to 3 `buyer_photos` | `{ "return_sn": "DEMO-MOCK-..." }`; all uploads are size/type-filtered and stored privately by the mock |
| `GET /api/v2/order/get_order_detail` | `order_sn_list` (comma-separated, max 50) | `{ "order_list": [Order] }`; unknown orders are not returned |
| `GET /api/v2/order/get_order_list` | `page_no` (starts at 0), `page_size` (1–100, default 100) | `{ "more": bool, "order_list": [Order] }`; scoped by `shop_id` |
| `GET /media/{nama}.svg` | | sample image, unsigned (public CDN-like URL) |
| `GET /healthz` | | `{"ok":true}` |

**Return**: `return_sn`, `order_sn`, `reason`, `text_reason`, `image` (URL), `refund_amount`, `currency` (`IDR`), `create_time`, `update_time`, `due_date` (0 = no deadline), `status`, `user.username`, `item[]` (`name`, `item_price`, `amount`). If a `REQUESTED` return is read after `due_date`, the mock persists an automatic full acceptance and returns status `AUTO_ACCEPTED`; seller actions after that return `409 deadline_passed`.

**ReturnDetail** adds `evidence[]`: `{ "name": "bottle.svg", "type": "image" }`. `name` is the file name in `seed/media/`, retrieved through `get_evidence_file`; `type` is `image` (photo) or `video`. For now, the seed contains only buyer photos; R-05 (package not received) intentionally has no evidence.

**Order**: `order_sn`, `order_status`, `create_time`, `ship_time`, `actual_shipping_fee`, `total_amount`, `item_list[]` (`item_name`, `model_quantity_purchased`, `model_original_price`).

Amounts are in rupiah (integers), and times are Unix seconds. The demo endpoint still passes through HMAC middleware; the app may use it only from the test-case page when `DEMO_MODE=true`, then read the return again through the normal GET endpoint.

## Initial data

`seed/cases.json`: 8 matching returns R-01…R-08 from `web/js/fixtures.js` (return_sn, order_sn, reason, buyer text, matching values). Times are written as relative values (`created_min_ago`, `due_in_min`, `updated_min_ago`) and calculated when the mock starts, so **restarting the mock is the same as reseeding and recalculates deadlines from now** (`make seed`, `make reset-demo`). File order is the returned order; the app assigns display numbers R-01, R-02, … according to arrival order.

Initial state: six returns are `REQUESTED`, R-05 is `SELLER_DISPUTE`, and R-08 is `ACCEPTED`. Dispute, offer, confirmation, proof, and one-round buyer-question state persists per shop in Postgres (`mock.shop_state`); only the seeded returns live in memory. A successful first G4 question triggers one synthetic text reply after a short delay when the internal callback URL and token are configured.

## Still guesses

- The `error` / `message` / `request_id` / `response` envelope and the contents of `request_id`.
- The `error_param` and `error_sign` error codes and their HTTP statuses (400 and 403).
- The field names of all objects above, including `more` and `return` in the return list and `order_list` in the order detail.
- Pagination: `page_no` is zero-based and `page_size` has a maximum of 100.
- Return `status` values: `REQUESTED`, `ACCEPTED`, `CANCELLED`, `JUDGING`, `CLOSED`, `PROCESSING`, `SELLER_DISPUTE` (from a secondary source).
- `reason` values: `NONRECEIPT`, `ITEM_DAMAGED`, `MISSING_ITEM`, `DIFFERENT_COLOR`, `WRONG_SIZE`. The last two are deliberately used so the UI labels match the fixture; the real Shopee codes may differ.
- `get_order_detail` / `get_order_list`: only some fields, and `ship_time` as the shipping-time field name.
- Unknown orders produce an empty list, not an error.
- `accept_offer` and `get_reverse_tracking_info` do not yet exist in the mock.
- `ask` (POST, body `shop_id`, `return_sn`, `question`, `idempotency_key`): records one G4 question per return. `question` is required and capped at 500 Unicode characters; a second question returns 409 `already_done`. The first question triggers one synthetic reply to the app's authenticated internal ingress when configured.
- `dispute` (POST, body `return_sn`, `reason`, `idempotency_key`): return → `SELLER_DISPUTE`. The same key is idempotent; a different action returns 409 `already_done`.
- `upload_proof` (POST multipart: fields `return_sn`, `idempotency_key`, file `proof_files`): file name, size, and sha256 are recorded. It is required after `dispute` (400 otherwise).
- `demo/set_dispute_result` (POST, only `DEMO_MODE`, body `return_sn`, `result: won|lost`): closes the dispute (`CLOSED` + `dispute_result`); the first result wins. Dispute/evidence/result state persists in `mock.shop_state`.
