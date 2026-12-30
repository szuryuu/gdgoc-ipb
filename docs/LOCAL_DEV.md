# Local development (without Docker)

This manual runs the full stack directly on the host for development. Docker Compose remains the quickest way to start everything (`make dev`), but it is not required.

## Parts of the application

| Part | Location | Address | Role | Needed? |
|---|---|---|---|---|
| **Database** | PostgreSQL 16; schema in `db/migrations`, queries in `db/queries` | `localhost:5432` | Stores application state (shops, cases, approvals, analysis cache) **and** mock marketplace state | Yes |
| **Mock marketplace** | `cmd/mock`, seed data in `seed/cases.json`, logic in `internal/mock/` | `localhost:8081` | HMAC-signed synthetic marketplace; supplies orders, returns, and evidence media | Yes, for full-stack development |
| **Backend (app server)** | `cmd/app`, logic in `internal/app/` | `localhost:8080` | HTTP API, Go rules, Gemini agent, approval gates, scheduler, migrations, and static frontend | Yes |
| **Frontend** | `web/` (vanilla HTML/CSS/JS, no build step) | Served by `cmd/app` at `localhost:8080` | Seller UI; embedded into the Go binary via `web/embed.go` | Yes |
| **Media storage** | `MEDIA_DIR` (default `var/media`) | Local directory | Buyer evidence and packing videos shared by `cmd/app` and `cmd/mock` | Yes |
| **External services** | Gemini API and FFmpeg | Network / host binary | Gemini observes evidence; FFmpeg extracts video frames | Yes for full stack; FFmpeg only when handling video |

There is no separate frontend dev server and no hot reload. Every change under `web/` goes into the Go binary on the next `go run` or `go build`, so restart `cmd/app` to see UI changes.

## 1. Prerequisites

- Go 1.26.11 (see `go.mod`), `make`, `openssl`, Python 3, Node.js (web tests)
- PostgreSQL 16, either installed on the host (`psql` on `PATH`) or run as a single container with Podman (see [3.1](#31-database)); Docker Compose is not used
- FFmpeg on `PATH` (`ffmpeg -version`); the Docker app image installs it, the host does not
- A Gemini API key in `.env` (`GEMINI_API_KEY`); `cmd/app` refuses to start without it

Linux (Debian/Ubuntu) example for PostgreSQL:

```bash
sudo apt install postgresql-16 postgresql-client-16 ffmpeg
sudo systemctl start postgresql
```

macOS (Homebrew) example:

```bash
brew install postgresql@16 ffmpeg
brew services start postgresql@16
```

## 2. Environment

```bash
make env
```

This creates `.env` from `.env.example` and fills local secrets (including `POSTGRES_PASSWORD`), without overwriting an existing `.env`. Fill in `GEMINI_API_KEY` before starting the app. `.env` is gitignored; never commit it.

Go binaries do **not** read `.env` automatically (only the Makefile does). In each shell where you run a service, load it first:

```bash
set -a; . ./.env; set +a
```

For local runs the defaults in `.env` already point at the host services: `DATABASE_URL` uses `localhost:5432`, `MARKETPLACE_BASE_URL=http://localhost:8081`, `APP_INTERNAL_URL=http://localhost:8080`, and `MEDIA_DIR=var/media`. `docker-compose.yml` overrides these when running in containers; do not change them just to run locally.

Create the PostgreSQL role and database once, using the password generated in `.env`. With a host PostgreSQL (Linux):

```bash
set -a; . ./.env; set +a
sudo -u postgres psql -v pw="$POSTGRES_PASSWORD" -c "CREATE ROLE returjaga LOGIN PASSWORD :'pw';"
sudo -u postgres psql -c "CREATE DATABASE returjaga OWNER returjaga;"
psql "$DATABASE_URL" -c "SELECT 1;"
```

With Podman running the `postgres:16` container (section 3.1), the role and database are created by the container's `POSTGRES_*` variables, so no `CREATE` is needed. If the role or database already exists, skip the `CREATE` statements.

Useful variables to tune while developing:

- `ANALYZE_ONLY=R-01,R-03` — analyze only selected seeded cases (saves Gemini quota).
- `GEMINI_MAX_CONCURRENCY=1` — cap concurrent model calls.
- `DEMO_MODE=true` — enable the `#/uji-kasus` test-case page and upload caps for demo shops.
- `WEB_API_MODE=http` (default) or `fixture` — injected into `<meta name="returjaga-api">` served by `cmd/app`. Even in `fixture` mode the backend still boots and needs the database and Gemini key.
- `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `GOOGLE_ALLOWED_EMAILS` / `GOOGLE_ALLOWED_DOMAIN` — enable Google login on `http://localhost:8080/auth/google/callback`; see [README "Google login"](../README.md#google-login) for Google Cloud Console setup.

## 3. Run the parts

Start from the repository root so relative `MEDIA_DIR` (`var/media`) resolves identically for both services:

```bash
mkdir -p var/media
```

### 3.1 Database

Keep PostgreSQL running as a normal host service, or start only the database container with Podman (no Compose stack):

```bash
set -a; . ./.env; set +a
podman run -d --name returjaga-postgres-local \
  -e POSTGRES_USER=returjaga \
  -e POSTGRES_PASSWORD="$POSTGRES_PASSWORD" \
  -e POSTGRES_DB=returjaga \
  -p 127.0.0.1:5432:5432 \
  -v returjaga_pgdata:/var/lib/postgresql/data \
  docker.io/library/postgres:16
podman exec returjaga-postgres-local pg_isready -U returjaga -d returjaga
```

Here `returjaga_pgdata` is a plain Podman volume (not Compose-managed). To use a clean database, use a new volume name; to stop or remove it later: `podman stop returjaga-postgres-local` / `podman rm returjaga-postgres-local`.

`cmd/app` runs the embedded `goose` migrations automatically on startup. To migrate without starting the app (local equivalent of `make migrate`, which is Docker-based):

```bash
set -a; . ./.env; set +a
GOOSE_DRIVER=postgres GOOSE_DBSTRING="$DATABASE_URL" go tool goose -dir db/migrations up
```

### 3.2 Mock marketplace (`cmd/mock`, :8081)

In terminal 1:

```bash
set -a; . ./.env; set +a
go run ./cmd/mock
```

`cmd/mock` requires `MARKETPLACE_PARTNER_ID` and `MARKETPLACE_PARTNER_KEY` (both generated or defaulted in `.env`), uses `DATABASE_URL` to persist shop state, and loads `seed/cases.json` on the first call to a shop. Check with `curl http://localhost:8081/healthz`.

### 3.3 Backend + frontend (`cmd/app`, :8080)

In terminal 2:

```bash
set -a; . ./.env; set +a
go run ./cmd/app
```

`cmd/app` requires `DATABASE_URL`, `SESSION_SECRET`, `GEMINI_API_KEY`, and `GEMINI_MODEL`; it migrates the database, starts the analysis queue and schedulers, then serves both the HTTP API and the embedded `web/` frontend on port `8080`. Check with `curl http://localhost:8080/healthz`, then open `http://localhost:8080` and choose "Coba dengan toko contoh".

For faster rebuild loops, `make build` produces `bin/app` and `bin/mock`; run `./bin/mock` and `./bin/app` with `.env` loaded instead of `go run`.

### 3.4 Frontend-only UI work (optional)

To iterate on `web/` without PostgreSQL, mock, or Gemini, `web/index.html` already defaults to `<meta name="returjaga-api" content="fixture">`, which uses in-memory sample data (`web/js/api-fixture.js`):

```bash
python3 -m http.server 8000 --directory web
```

Open `http://localhost:8000`. When switching back to the real backend, keep `WEB_API_MODE=http` so `cmd/app` replaces the meta tag with `http`.

### 3.5 Design tokens

`design/tokens.json` is the single source of visual values. After editing it, run `make tokens` to regenerate `web/css/tokens.css`, then restart `cmd/app`. `make lint` verifies the generated CSS is current.

## 4. Resetting local state

Mock shop state is persisted in PostgreSQL, so restarting `cmd/mock` alone does **not** recreate seeded deadlines. To clear demo shops and mock state while keeping the Gemini analysis cache (local equivalent of `make demo-reset`), use `psql "$DATABASE_URL"` with a host PostgreSQL, or `podman exec -i returjaga-postgres-local psql -U returjaga -d returjaga` with Podman:

```bash
set -a; . ./.env; set +a
psql "$DATABASE_URL" -f scripts/demo-reset.sql
# or: podman exec -i returjaga-postgres-local psql -U returjaga -d returjaga -f scripts/demo-reset.sql
# restart cmd/mock, then run ./scripts/demo-warm.sh to warm the cache
```

To wipe everything, drop and recreate the database (or `TRUNCATE mock.shop_state` for mock state only), remove `var/media`, and restart `cmd/mock` followed by `cmd/app`.

`./scripts/demo-warm.sh` works locally as-is (targets `http://localhost:8080`) and needs `GEMINI_API_KEY` plus model quota.

## 5. Checks

With PostgreSQL running locally:

```bash
set -a; . ./.env; set +a
REQUIRE_DB=1 go test -count=1 ./...
node --test web/test/*.test.mjs
make lint
./scripts/secret-scan.sh
```

`REQUIRE_DB=1` ensures database tests fail instead of being silently skipped when PostgreSQL is unavailable. `make test` and `make migrate` start PostgreSQL through Docker Compose, so use the commands above for a Docker-free workflow.
