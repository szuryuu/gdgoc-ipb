# SaksiRetur

SaksiRetur helps marketplace sellers check return evidence before they answer a return request.

**Check the evidence before you answer a return.**

---

## Features

**Evidence check**  
SaksiRetur compares buyer photos/videos with the seller's packing video, including timestamps and frames. The working evidence-analysis feature uses synthetic demo data.

**Rules decide, the model observes**  
Go rules compute accept, partial-refund, and dispute options with their rupiah costs; Gemini observes evidence and writes explanations but never decides. Accept returns and partial refunds are working.

**Human approval gates**  
G1 and G2 require seller approval. Each marketplace write uses a verified, single-use token bound to the approved payload hash.

**Dispute evidence PDF**  
The working G2 flow prepares a deterministic evidence package PDF, sends the dispute and evidence to the mock marketplace, and records decision history.

**Agent timeline (SSE)**  
The app streams case-analysis steps through Server-Sent Events and keeps the trace in the case timeline. Return synchronization and the demo shop flow are working.

**Telegram notifications**
Connect a private Telegram chat to receive new-return and two-hour deadline notifications. The queue refreshes while it is open, and every message links back to the case.

**G3 counter-offers (coming soon)**
Accepting a buyer's counter-offer through the G3 approval flow is still coming soon.

---

## Architecture

```mermaid
flowchart LR
    Browser["Browser<br/>web/ (no build step)"] --> App["cmd/app<br/>Go"]
    App --> DB[(Postgres)]
    App --> Gemini["Gemini API"]
    App --> FFmpeg["FFmpeg"]
    App -->|read| Mock["cmd/mock<br/>HMAC-signed mock marketplace"]
    App -->|marketplace write request| Gate{"Approval gate<br/>verified token before every write"}
    Gate -->|approved write| Mock
```

The browser talks only to `cmd/app`. The app stores application state in Postgres, uses Gemini for evidence observation, uses FFmpeg for video frames, and reads or writes through the HMAC-signed mock marketplace. Every marketplace write passes through the approval gate first.

All demo shops, buyers, orders, and return requests are synthetic. The mock marketplace is modeled after the public Shopee Returns API v2 format; field names have not been verified. It is not an official Shopee integration.

## Tech Stack

| Component | Type | Role |
|---|---|---|
| `web/` | Vanilla HTML, CSS, and JavaScript | Browser UI with no build step |
| `cmd/app` | Go 1.26.11 | Application server |
| `cmd/mock` | Go 1.26.11 | HMAC-signed mock marketplace |
| PostgreSQL | Docker image `postgres:16` | Application and mock state |
| `pgx` | Go module v5.13.0 | PostgreSQL driver and client |
| Gemini API | Go module `google.golang.org/genai` v1.82.0 | Evidence observation |
| FFmpeg | Alpine package in the app image | Extract video frames |
| `goose` | Go tool v3.30.2 | Database migrations |
| `sqlc` | Go tool | Generate Go query code |
| `gopdf` | Go module v0.40.0 | Evidence package PDFs |
| Docker Compose | Docker Compose configuration | Run the app, mock marketplace, and PostgreSQL |

## Quick Start

1. **Prerequisites**

   Install Go, Docker with Docker Compose, `make`, `openssl`, Python 3, and Node.js. FFmpeg is needed only when running the app outside Docker.

2. **Configure**

   ```bash
   make env
   ```

   This creates `.env` from `.env.example` and generates local secrets. Do not commit `.env`.

3. **Run**

   ```bash
   make dev
   ```

   Open `http://localhost:8080` and select "Coba dengan toko contoh" (Try with a demo shop). The app listens on port `8080`; the mock marketplace listens on port `8081`.

4. **Reset demo data**

   ```bash
   make demo-reset
   make demo-warm
   make reset-demo
   ```

   `demo-reset` clears demo shops and mock state while preserving the analysis cache, then warms a new demo shop. `demo-warm` creates a demo shop and warms analysis after the stack is running. `reset-demo` removes Docker volumes and local demo state, then rebuilds the stack.

## Environment Variables

The names below come from `.env.example`; values are intentionally omitted.

```bash
# PostgreSQL connection used by the app.
DATABASE_URL
# PostgreSQL container password used by Docker Compose.
POSTGRES_PASSWORD
# Gemini API credential.
GEMINI_API_KEY
# Development text/image model name.
GEMINI_MODEL
# Video model name.
GEMINI_VIDEO_MODEL
# Maximum concurrent model calls.
GEMINI_MAX_CONCURRENCY
# Comma-separated case IDs to analyze; empty means all cases.
ANALYZE_ONLY
# Estimated input token price per million tokens in USD.
GEMINI_PRICE_IN_PER_M
# Estimated output token price per million tokens in USD.
GEMINI_PRICE_OUT_PER_M
# Mock marketplace base URL.
MARKETPLACE_BASE_URL
# Mock marketplace partner ID.
MARKETPLACE_PARTNER_ID
# Mock marketplace signing key.
MARKETPLACE_PARTNER_KEY
# Mock marketplace shop ID.
MARKETPLACE_SHOP_ID
# Marketplace webhook secret.
WEBHOOK_SECRET
# Session-signing secret.
SESSION_SECRET
# Approval-token lifetime in minutes.
APPROVAL_TOKEN_TTL_MINUTES
# Public app base URL.
APP_BASE_URL
# Google OAuth client ID.
GOOGLE_CLIENT_ID
# Google OAuth client secret.
GOOGLE_CLIENT_SECRET
# Google OAuth callback URL (https in production, http on localhost).
GOOGLE_REDIRECT_URL
# Comma-separated Google emails allowed to sign in.
GOOGLE_ALLOWED_EMAILS
# Google Workspace domain allowed to sign in (without @).
GOOGLE_ALLOWED_DOMAIN
# Telegram BotFather token; empty disables Telegram notifications.
TELEGRAM_BOT_TOKEN
# Private media directory.
MEDIA_DIR
# Enables the test-case page and upload caps for connected shops.
DEMO_MODE
# Accepted test-case and packing-video uploads per day, all shops while DEMO_MODE=true.
DEMO_UPLOAD_DAILY_CAP
# Same uploads per day, per connected shop.
DEMO_UPLOAD_SESSION_DAILY_CAP
# New demo shops per client IP per hour.
DEMO_MAX_PER_HOUR
# Total active demo shops.
DEMO_MAX_SHOPS
# Evidence checks per month, per demo shop.
DEMO_CHECKS_PER_MONTH
# Trusted proxy CIDRs for reading the client IP from X-Forwarded-For.
TRUSTED_PROXIES
# Browser API mode: http or fixture.
WEB_API_MODE
```

## Deploy

### Google login

Google login uses OAuth 2.0 Authorization Code + PKCE (S256) with local RS256 ID-token verification against Google's JWKS and a single-use HttpOnly state cookie. It stays disabled (`google_login: false`, `501` on `/auth/google/start`) until `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, and a valid `GOOGLE_REDIRECT_URL` are set. An account allowlist is optional for local testing but strongly recommended before production.

1. In [Google Cloud Console](https://console.cloud.google.com/), select or create a project and enable the **Google Identity / People API** if you want directory details (not required for `openid email profile`).
2. **APIs & Services → OAuth consent screen:** choose **Internal** if you use a Google Workspace domain, otherwise **External**. For External in testing, add every allowed seller email under **Test users**; publish the app before allowing arbitrary accounts (still gated by the allowlist below). Do not request sensitive scopes — the app only asks for `openid email profile`.
3. **APIs & Services → Credentials → Create credentials → OAuth client ID → Web application.** Add the exact callback URI under **Authorized redirect URIs**:
   - Local: `http://localhost:8080/auth/google/callback`
   - Production: `https://<your-domain>/auth/google/callback` (HTTPS is required outside localhost; the app refuses plaintext HTTP redirect URLs for non-local hosts).
   - If the app is behind a proxy, make sure `APP_BASE_URL` matches the public origin, or set `GOOGLE_REDIRECT_URL` explicitly. Session and `state` cookies are `HttpOnly; SameSite=Lax`, and get the `Secure` flag automatically when `APP_BASE_URL` starts with `https://`.
4. Copy the **Client ID** and **Client secret** into `.env` as `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET`. Never commit `.env`; `scripts/secret-scan.sh` checks the tracked files.
5. Restrict who can sign in (optional for local development, strongly recommended for production; if both are set, both must match):
   - `GOOGLE_ALLOWED_EMAILS=owner@example.com,admin@example.com`
   - `GOOGLE_ALLOWED_DOMAIN=example.com` (Workspace `hd` claim must also match when present)
6. In production serve over HTTPS with `APP_BASE_URL=https://<your-domain>` and keep `TRUSTED_PROXIES` limited to your reverse proxy CIDRs. Restart `cmd/app`; `GET /api/capabilities` should report `"google_login": true` and the Google button on the login page becomes active.

Security notes: the client secret is only used server-side to exchange the authorization code; Google tokens are never stored in the database. The database stores a keyed `google_sub` and a hashed session token (`HMAC-SHA256` with `SESSION_SECRET`), and each Google identity maps to one stable non-demo shop. Rotate `GOOGLE_CLIENT_SECRET` in Google Cloud Console if it leaks, and rotate `SESSION_SECRET` to invalidate all sessions.

### Demo limits

Every demo limit is read from the environment at startup, so nothing below needs a rebuild. Values must be integers `>= 0`; an invalid value stops the app at startup instead of silently falling back to the default. The app logs the values it uses in one `batas demo` line, so check that line first when a limit does not behave as expected.

| Variable | What it limits | Scope | Default | Suggested for judging |
|---|---|---|---|---|
| `DEMO_UPLOAD_DAILY_CAP` | Accepted uploads per day (test case and packing video); resets at 00:00 WIB | All connected shops when `DEMO_MODE=true` | `10` | `50` |
| `DEMO_UPLOAD_SESSION_DAILY_CAP` | Same uploads, per connected shop (one sign-in = one shop) | Per shop | `2` | `5` |
| `DEMO_MAX_PER_HOUR` | New demo shops (`POST /api/session/demo`) per hour; resets on the hour; a request with a valid demo session does not count | Per client IP | `30` | `60` |
| `DEMO_MAX_SHOPS` | Active demo shops; when full, the oldest idle shop is deleted, and sign-in is refused if none is idle | All demo shops | `200` | `200` |
| `DEMO_CHECKS_PER_MONTH` | Evidence checks per calendar month (WIB); cached results and re-checks of the same case do not count | Per demo shop | `10` | `20` |

Meaning of `0`: `DEMO_MAX_PER_HOUR` and `DEMO_MAX_SHOPS` become unlimited, `DEMO_CHECKS_PER_MONTH` follows the shop plan (Gratis: 10), and the two upload caps close uploads. When `DEMO_MODE=true`, upload caps apply to every connected shop, including shops signed in with Google.

When a limit is hit the seller sees a message that names the limit and when it reopens (for example "Coba lagi dalam 23 menit (sekitar pukul 15.00 WIB)"), and the response carries a `Retry-After` header.

Suggested `.env` for the judging period:

```bash
DEMO_MODE=true
DEMO_UPLOAD_DAILY_CAP=50
DEMO_UPLOAD_SESSION_DAILY_CAP=5
DEMO_MAX_PER_HOUR=60
DEMO_MAX_SHOPS=200
DEMO_CHECKS_PER_MONTH=20
TRUSTED_PROXIES=172.16.0.0/12
```

Notes:

- **Apply changes with `docker compose up -d`.** `docker compose restart` keeps the old container environment, so the app keeps running with the previous values. Confirm with `docker compose exec app printenv DEMO_UPLOAD_DAILY_CAP` and the `batas demo` log line.
- **Shared networks and proxies.** Judges may share one network, which is why the hourly sign-in limit is per IP and defaults to 30. Behind Docker, the app sees the bridge gateway (for example `172.18.0.1`) as the client of every request, so without `TRUSTED_PROXIES` all visitors share one `DEMO_MAX_PER_HOUR` allowance. Set `TRUSTED_PROXIES` to the CIDR of the proxy hop (Docker bridge networks are typically inside `172.16.0.0/12`) and make the reverse proxy send `X-Forwarded-For`. Only list proxies you control; the header is ignored for any other sender.
- **Raising the per-shop upload cap raises check usage.** Each new upload is a new check, so keep `DEMO_CHECKS_PER_MONTH` above the seed cases that are not cache-warmed (`make demo-warm`) plus `DEMO_UPLOAD_SESSION_DAILY_CAP`.
- **Gemini quota is separate.** These caps do not change Gemini's own daily and per-minute quota; see `GEMINI_MAX_CONCURRENCY`.
- **Clearing counters.** `make demo-reset` deletes demo shops (which also drops their per-shop upload counters) and clears the sign-in counters. It does **not** clear the global daily upload counter, which only resets at 00:00 WIB; to clear it by hand before a test run: `docker compose exec postgres psql -U saksiretur saksiretur -c 'DELETE FROM demo_upload_global_usage'`.

## Documentation

- [API contract](docs/API.md)
- [Contributing](docs/CONTRIBUTING.md)
- [Development](docs/DEVELOPMENT.md)
- [Mock marketplace API](docs/MOCK_API.md)
- [Roadmap](docs/ROADMAP.md)
- [Rules](docs/RULES.md)

## AI assistance

SaksiRetur uses Gemini; development used Claude for planning, brainstorming, and UI design references, and DeepSeek V4.1 Pro as the coding agent. All output was reviewed by the team.

## License

MIT License — see [LICENSE](LICENSE) for details.
