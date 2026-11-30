# M0 — Foundation

**Branch:** `feat/m0-foundation`
**Depends on:** nothing.
**Read first:** `AGENTS.md`, `SPEC.md` §2–§4, §7 (auth/session tables), §9.

## Status

**Done** — 2026-11-30, branch `feat/m0-foundation`. `make check` green; end-to-end
smoke test (setup → invite → accept → logout) passed against the built binary.

Deliberate additions and findings, so later sessions are not surprised:

- `GET /api/v1/setup` returns `{ "needs_setup": bool }`. It is public and lets a
  fresh instance redirect to `/setup` instead of showing an impossible login form.
  Not in the original brief; it is required by the login page.
- SvelteKit 3 no longer reads `svelte.config.js`. The adapter is configured inside
  `sveltekit({...})` in `web/vite.config.ts`, and `$lib` is an explicit alias.
- Lint is `svelte-check`, not eslint — see `docs/decisions/0001-lint-tooling.md`.
- `make test` brings Postgres up and runs `go test -p 1` because packages share
  one test database. Do not remove `-p 1` without giving each package its own DB.

## Goal

A running skeleton you can log into. No household features yet — but the
tenancy model, the auth boundary and the build/deploy story are final, because
everything else is built on top of them.

At the end of M0, two people can create an account in the same household, log in
from two browsers, and see the shell of the app. `make up` produces a single Go
binary serving the embedded SPA.

## Scope

In:

- Repo scaffolding: `backend/`, `web/`, `Makefile`, `docker-compose.yml`,
  `.env.example`, `.gitignore`, `README.md` quickstart.
- Postgres 17 service + a named volume.
- `goose` migrations, `sqlc` wired and generating.
- `httpx`: JSON decode/encode, problem+json errors, request id, structured logging,
  panic recovery, CSRF guard, session middleware.
- `auth`: Argon2id hashing, session create/validate/rotate/revoke, login, logout,
  first-run setup, invitations.
- `household`: read/update the current household.
- SPA: login, setup, invite acceptance, app shell with navigation, settings page.
- `make backup`.

Out: any task/shopping/meal code. No subjects table yet.

## Schema delta (migration `0001_init.sql`)

`households`, `users`, `household_members`, `invitations`, `sessions` exactly as
specified in `SPEC.md` §7. Notes:

- `users.email` gets `CREATE UNIQUE INDEX users_email_lower_key ON users (lower(email))`.
  Normalize to lowercase in Go before writing; do not rely on the DB alone.
- `household_members.role` has a `CHECK (role IN ('owner','member'))`.
- `sessions.token_hash` stores the SHA-256 of the cookie value, never the value.
- Seed nothing. Setup creates the first household.

## API

```
POST   /api/v1/setup                       -> 201 {household,user,session}  | 409 if users exist
GET    /api/v1/setup                       -> 200 {needs_setup: bool}       (public)
POST   /api/v1/auth/login                  -> 200 {user,household}          | 401
POST   /api/v1/auth/logout                 -> 204
GET    /api/v1/me                          -> 200 {user,household,role}     | 401
GET    /api/v1/household                   -> 200
PATCH  /api/v1/household                   -> 200  {name?, timezone?}
POST   /api/v1/invitations                 -> 201 {invite_url, expires_at}  (owner|member)
POST   /api/v1/invitations/{token}/accept  -> 200 {user,household,session}
GET    /api/v1/health                      -> 200 {status:"ok", db:"ok"}
```

Rules that the tests must pin down:

- `/setup` returns 409 once any user exists.
- Login failure is a generic 401 — never reveal whether the email exists.
- The session cookie is `HttpOnly`, `SameSite=Lax`, `Secure` when `APP_BASE_URL`
  is `https`. 30-day expiry, `last_seen_at` refreshed at most once per hour.
- `POST`/`PATCH`/`DELETE` without `X-Requested-With: casa-rotinas` -> 403.
- A request to any `/api/v1/*` except `/health`, `/setup`, `/auth/login` and
  `/invitations/{token}/accept` without a session -> 401.

## Config (`.env.example`)

```
DATABASE_URL=postgres://casa:casa@localhost:5432/casa?sslmode=disable
APP_BASE_URL=http://localhost:8080
APP_PORT=8080
SESSION_SECRET=change-me-32-bytes-minimum
INVITE_TTL_HOURS=168
LOG_LEVEL=info
```

`SESSION_SECRET` is used to sign the session-cookie fingerprint (HMAC over the
token). Validate length at startup and refuse to boot if it is the example value
in production mode.

## UI

- `/setup` — household name + owner name + email + password. Disabled and
  redirected if already set up.
- `/login` — email + password, error state, loading state.
- `/invite/[token]` — name + password, shows the household name and inviter.
- `/` — placeholder "Hoje" screen: greeting with the member name and an empty
  state pointing at the next milestones.
- `/settings` — household name + timezone, "convidar" button that reveals a
  copyable invite link, logout.
- Shell: top bar on desktop with nav; bottom tab bar on mobile (`Hoje`, `Tarefas`,
  `Compras`, `Mais`). Items without a milestone yet are disabled with a tooltip.

## Verification

```bash
make down && docker compose down -v     # fresh
make dev
curl -s localhost:8080/api/v1/health
```

1. `/setup` creates the household; reloading `/setup` redirects to `/`.
2. Create an invite from `/settings`, open it in a private window, accept, log in.
3. Both sessions see the same household name.
4. `curl -XPOST /api/v1/auth/logout -b jar` then `GET /api/v1/me` -> 401.
5. `curl -XPOST /api/v1/invitations` without the CSRF header -> 403.
6. `make up` serves the built SPA from the Go binary with no `node` process.
7. `make check` green.

## Checklist

- [x] compose + Makefile + `.env.example` + README quickstart
- [x] migrations 0001 + `make sqlc` generating without diff
- [x] `httpx` middleware chain complete (R8, R9, R10, R12)
- [x] Argon2id params implemented as specified
- [x] setup / login / logout / me / household / invitations
- [x] SPA routes: setup, login, invite, today placeholder, settings
- [x] responsive shell (bottom tabs at 375px, top nav at 1280px)
- [x] `make backup` writes a dated dump
- [x] httptest coverage for every endpoint above
- [x] `make check` green

## Handoff

```
Implement milestone M0 of casa-rotinas. Read AGENTS.md, SPEC.md and
docs/milestones/M0-foundation.md first; follow the checklist there exactly.
Work on branch feat/m0-foundation. Run `make check` before finishing and update
the checklist. Do not start M1 (tasks) — only the foundation.
```

Next: `M1-tasks.md`.