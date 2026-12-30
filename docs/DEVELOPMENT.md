# Development

## Requirements

Install Go 1.26.11, Docker with Docker Compose v2, `make`, `openssl`, Python 3, and Node.js for the web tests. FFmpeg is required only when running the app outside Docker; the app image installs it. The repository's Go tools include `goose` and `sqlc`.

## Environment

Run `make env` to create `.env` from `.env.example` and generate local secrets. Keep `.env` local and do not commit it. `.env.example` documents the environment-variable names and their uses; it contains no secret values.

## Running locally

Run:

```bash
make dev
```

This starts PostgreSQL, the mock marketplace, and the app with Docker Compose. The app is available at `http://localhost:8080`; the mock marketplace is at `http://localhost:8081`. To run each part directly on the host without Docker, see [Local development (without Docker)](LOCAL_DEV.md). Stop the stack with:

```bash
make down
```

The app runs its migrations when it starts. Sign in through the demo-shop flow in the UI.

## Database

- `make migrate` starts PostgreSQL if needed and runs the migrations without starting the app.
- `make seed` restarts the mock marketplace. The mock reloads its seed data and recalculates deadlines from the current time.
- `make sqlc` generates Go query code from `db/queries` using the local `sqlc` tool.

## Tests

- `make test` starts PostgreSQL, then runs `REQUIRE_DB=1 go test ./...`. Database tests must run; they are not silently skipped.
- `make test-web` runs `node --test web/test` for Process timeline logic and seller language.

## Design tokens

`design/tokens.json` is the source of visual values. Run `make tokens` to generate `web/css/tokens.css`. `make lint` checks that the generated CSS is current.

## Demo shops

- `make demo-warm` requires the app, mock marketplace, and PostgreSQL to be running. It creates one demo shop, triggers case synchronization, waits for its analysis to finish, and warms the analysis cache.
- `make demo-reset` restarts the mock, deletes demo shops and their related data, clears demo rate limits, preserves `analysis_cache`, and runs `demo-warm` again.
- `make reset-demo` removes Docker volumes and local demo state, then rebuilds and starts the stack from an empty local database. Use it when you need a full reset; use `demo-reset` when the shared analysis cache should remain.

## Gemini usage

Run `make gemini-usage` with `.env` and PostgreSQL available to report today's model calls, token counts, and estimated cost. The model names are configured through `GEMINI_MODEL` and `GEMINI_VIDEO_MODEL` in `.env.example`; keep API keys and variable values out of documentation.

## Facts

`docs/facts.env` stores the manually maintained facts. Run:

```bash
make facts
```

The command regenerates `docs/FACTS.md` from the repository and the values in `docs/facts.env`.
