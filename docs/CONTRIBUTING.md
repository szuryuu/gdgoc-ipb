# Contributing

Two people, one repository. These rules keep the Git history readable and keep `main` runnable.

## Setup

See [Development](DEVELOPMENT.md) for environment setup and tooling.

## Before submitting

1. Run `make lint` to run `go vet`, check `gofmt`, and verify `tokens.css` against `tokens.json`.
2. Run `make test` to start PostgreSQL and run `go test ./...`; database tests must run.
3. Run `make test-web` to test Process timeline logic and seller language (`node --test web/test`).
4. Stage the intended changes, then run `make secrets` to scan the Git index.
5. Do not commit `.env`, `var/`, or any secrets. `.env.example` must not contain secret values.
6. For UI changes, follow `AGENTS.md` and `design/DESIGN.md`. All colors, fonts, sizes, and radii come from `design/tokens.json`; add new values there, then run `make tokens`.

## Project design principles

- **Rules decide; the model observes.** Go rules calculate the options and amounts; the model observes evidence and writes explanations.
- **Approval gates protect marketplace writes.** No marketplace write occurs without a verified, single-use approval token bound to the approved payload.
- **Synthetic data only.** Demo shops, buyers, orders, and return cases are fictional; do not add real personal data.
- **The web UI has no build step.** The frontend is vanilla JavaScript served from the Go application.
- **Design tokens are the source of visual values.** Reuse `design/tokens.json` and its generated `web/css/tokens.css` instead of adding ad hoc values.
- **Tests stay next to the code.** Go tests live with their packages, and web tests live under `web/test`.

## Commit messages

[Conventional Commits 1.0.0](https://www.conventionalcommits.org/en/v1.0.0/), **in English**.

```
type(scope): subject

body (optional)

Refs: ...
```

- **type:** `feat`, `fix`, `docs`, `style`, `refactor`, `test`, `build`, `ci`, `chore`, `perf`.
- **scope** (optional): `app`, `mock`, `web`, `db`, `design`, `deploy`, `docs`, `api` (the contract in `docs/API.md`).
- **subject:** imperative sentence, starts with a lowercase letter, no period at the end, maximum 72 characters.
- **body** (when needed): wrap at 72 characters; explain what and why, not how. Put follow-up work on a `Refs:` line, not in a TODO sentence.
- **One logical change per commit.** Do not use "update files", "wip", or "misc".
- For breaking compatibility changes, add `!` after the scope (`feat(app)!: ...`) and explain it in the body with `BREAKING CHANGE:`.

Examples:

```
feat(app): verify approval token before marketplace writes
fix(web): show first 8 characters of payload_hash only
docs: add per-session demo shop to roadmap
test(db): cover concurrent token consumption
```

## Pull request process

- `main` must remain runnable and pass `make lint` and `make test`. Do not commit directly to `main` after the initial history.
- Work on a branch named `feat/<scope>-<short-description>` or `fix/<scope>-<short-description>`, for example `feat/app-demo-shop-per-session` or `fix/web-queue-checking-text`.
- Open a pull request to `main`. The repository owner reviews and merges it.
- Merge with **squash**; the PR title becomes the commit message and must follow the rules above.
- Do not force-push to `main` or rewrite history that has already been pushed.

## License

MIT — see [LICENSE](../LICENSE).
