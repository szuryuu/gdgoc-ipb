# Clockwork

Clockwork helps marketplace sellers check return evidence before they answer a return request.
Check the evidence before you answer a return.
Tech League 2026 Software Development, GDG on Campus IPB University, theme "Agentic Era: Human-AI Collaboration in the Digital Economy". Team Air Kampus Enjoyer.
Live demo: TODO (added after deploy)

---

## Features

- **Evidence check**
  Clockwork compares buyer photos/videos with the seller's packing video, including timestamps and frames. The working evidence-analysis feature uses synthetic demo data.
- **Rules decide, the model observes**
  Go rules compute accept, partial-refund, and dispute options with their rupiah costs; Gemini observes evidence and writes explanations but never decides. Accept returns and partial refunds are working.
- **Human approval gates**
  G1 and G2 require seller approval. Each marketplace write uses a verified, single-use token bound to the approved payload hash.
- **Dispute evidence PDF**
  The working G2 flow prepares a deterministic evidence package PDF, sends the dispute and evidence to the mock marketplace, and records decision history.
- **Agent timeline (SSE)**
  The app streams case-analysis steps through Server-Sent Events and keeps the trace in the case timeline. Return synchronization and the demo shop flow are working.
- **Shop connection and counter-offers (coming soon)**
  Shop connection, Telegram notifications, packing-video upload, and G3 counter-offers are coming soon.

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
# Telegram bot token.
TELEGRAM_BOT_TOKEN
# Private media directory.
MEDIA_DIR
# Enables the test-case page for demo shops.
DEMO_MODE
# Browser API mode: http or fixture.
WEB_API_MODE
```

## Documentation

- [API contract](docs/API.md)
- [Contributing](docs/CONTRIBUTING.md)
- [Development](docs/DEVELOPMENT.md)
- [Demo](docs/DEMO.md)
- [Mock marketplace API](docs/MOCK_API.md)
- [Product requirements](docs/PRD.md)
- [Roadmap](docs/ROADMAP.md)
- [Rules](docs/RULES.md)

## AI assistance

Clockwork uses Gemini; development used Claude for planning, brainstorming, and UI design references, and DeepSeek V4.1 Pro as the coding agent. All output was reviewed by the team.

## License

MIT License — see [LICENSE](LICENSE) for details.
