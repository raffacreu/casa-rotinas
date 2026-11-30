# AGENTS.md

Operational contract for AI agents working in this repository.

**Read this file and `SPEC.md` before every task.** Then read only the milestone
brief you were asked to implement. Do not explore the whole repo.

- UI copy: **Brazilian Portuguese** (`pt-BR`).
- Code, identifiers, comments, migrations, commit messages, docs: **English**.
- Reply to the human in **Portuguese** unless they write in English.

---

## 1. Project

`casa-rotinas` is a self-hosted household routine manager for a couple. It tracks
recurring chores, shopping lists, home maintenance, health/pet care and meal
planning. It is multi-household from day one (the repo is open source), but the
primary deployment is a single household on a home server.

Non-negotiable product properties: works well on a phone, loads fast on LAN,
data stays on the household's machine, no third-party SaaS dependency.

## 2. Stack

| Layer      | Choice                                                                 |
| ---------- | ---------------------------------------------------------------------- |
| Backend    | Go (>= 1.24), stdlib `net/http` mux, `pgx/v5`, `sqlc`                  |
| Database   | PostgreSQL 17 via Docker Compose                                        |
| Migrations | `goose`, plain SQL in `backend/migrations`                             |
| Frontend   | Svelte 5 (runes) + SvelteKit `adapter-static` (SPA mode) + Vite + TypeScript |
| Styling    | Tailwind CSS 4; hand-rolled components in `web/src/lib/ui`             |
| Deploy     | one Go binary with the SPA embedded via `//go:embed`                   |

SvelteKit 3 note: there is **no** `svelte.config.js`. The adapter and all kit
options live inside `sveltekit({...})` in `web/vite.config.ts`. `$lib` is an
explicit Vite alias plus a `paths` entry in `web/tsconfig.json`; the implicit
alias was removed in SvelteKit 3.

No ORM. No Angular. No new framework. A new dependency needs a one-line
justification in the PR/commit description.

Go module path: `github.com/kraven_pedra/casa-rotinas`.

## 3. Repo map

```
backend/
  cmd/server/main.go          # wiring only: config, db pool, router, background jobs
  internal/config/            # env parsing, validated at startup
  internal/db/                # sqlc-generated code — NEVER hand-edit
  internal/httpx/             # middleware, JSON helpers, problem+json errors
  internal/auth/              # password hashing, sessions, invites, CSRF guard
  internal/household/         # household + members
  internal/subjects/          # person | pet | appliance
  internal/tasks/             # tasks + RRULE
  internal/occurrences/       # materialization job + completion
  internal/shopping/          # lists + items
  internal/meals/             # recipes + weekly plan
  migrations/                 # goose SQL, append-only
  queries/                    # *.sql consumed by sqlc
web/
  src/routes/                 # file-based routes
  src/lib/api/                # typed fetch client (one module per domain)
  src/lib/ui/                 # Button, Input, Dialog, Sheet, Card, Checkbox...
  src/lib/dates.ts            # calendar-date helpers (see R4)
docs/
  milestones/                 # M0..M5 briefs, one per session
  decisions/                  # short ADRs when deviating from SPEC
```

## 4. Commands

```bash
make dev          # db up + backend (air) + web (vite) in parallel
make up           # docker compose up --build (single-binary, prod-ish)
make down         # stop everything
make migrate      # goose up
make migrate-new name=add_tasks
make sqlc         # regenerate backend/internal/db from queries/ + migrations/
make test         # go test ./... && npm test
make lint         # gofmt -l, go vet, svelte-check (see docs/decisions/0001)
make check        # lint + test  <-- required before "done"
make seed         # demo household with sample data
make backup       # pg_dump into ./backups/
```

If a command is missing, add it to the Makefile — never leave it undocumented.

## 5. Hard rules

Each rule is testable. Cite the rule number when a reviewer asks.

- **R1 — Tenancy.** Every table except `users` carries `household_id`. Every query
  filters by the household of the current session. **Never** read `household_id`
  from the request body, query string or path. It comes from the session, full stop.
- **R2 — Secrets out.** Never serialize `password_hash`, session tokens or invite
  tokens. Invite tokens are returned exactly once, at creation.
- **R3 — IDs.** UUIDv7 generated in Go (`uuid.NewV7()`). No auto-increment primary
  keys, no sequential ids in URLs.
- **R4 — Time.** Timestamps are `timestamptz`, stored and compared in UTC. Calendar
  dates are `date` columns and `YYYY-MM-DD` strings in the frontend — never a
  `Date` object. "Today"/"overdue" are computed in `households.timezone`.
- **R5 — Money.** `numeric(12,2)`, never float. (Applies from v2.)
- **R6 — Migrations are append-only.** Never edit a migration that is already on
  `main`. Add a new one.
- **R7 — Generated code.** `backend/internal/db/` is sqlc output. Change the SQL in
  `queries/`, run `make sqlc`, never patch the generated file.
- **R8 — CSRF.** Every state-changing request must carry
  `X-Requested-With: casa-rotinas` and a valid session cookie. Otherwise `403`.
- **R9 — Errors.** API errors are `application/problem+json`
  (`{type,title,status,detail,errors?}`). Never leak internal error strings to the
  client; log them with a correlation id.
- **R10 — Request size.** JSON bodies are wrapped in `http.MaxBytesReader` (1 MB)
  and decoded with `DisallowUnknownFields()`.
- **R11 — Validation at the boundary.** Field-level failures go in the `errors` map
  of the problem+json body, keyed by field name.
- **R12 — No panics in request paths.** Wrap errors with `fmt.Errorf("ctx: %w", err)`
  and let a single middleware convert to a 500 problem+json.
- **R13 — Dates in the frontend** go through `web/src/lib/dates.ts`. No manual
  `toISOString()` arithmetic, no timezone guessing.
- **R14 — Every list view** handles empty, loading and error states. Empty states
  have a next action, not just "nada aqui".
- **R15 — Mobile first.** Design at 375px, verify at 1280px. Touch targets >= 44px.
- **R16 — Accessibility.** Every input has a visible label; icon-only buttons have
  `aria-label`; modals trap focus and close on `Esc`.
- **R17 — No secrets in the repo.** Config comes from env. `.env.example` documents
  every variable with a safe default.
- **R18 — Tests.** Business logic in Go is unit-tested; every endpoint gets at least
  one `httptest` case (happy path + one failure). Pure frontend logic is tested with
  Vitest. No snapshot tests.
- **R19 — Focused diffs.** Do not reformat, rename or "clean up" files outside the
  current milestone. No drive-by refactors.
- **R20 — No time travel.** Do not implement anything from a later milestone. If you
  need it, add `TODO(M<n>): reason` and mention it in your summary.

## 6. API conventions

- Base path `/api/v1`. JSON only. `snake_case` in JSON, `camelCase` in TypeScript
  types (map at the client boundary).
- Resources are plural nouns; actions are `POST /{resource}/{id}/{verb}` only when
  the verb is genuinely not a state change expressible by PATCH.
- Collections return `{ "items": [...], "next_cursor": null }` so pagination can be
  added later without breaking clients.
- Auth is a cookie session (`sid`), `HttpOnly`, `SameSite=Lax`, `Secure` when the
  request is HTTPS, 30-day sliding expiry. No bearer tokens.
- Every endpoint that belongs to a household requires an authenticated session; the
  household comes from `household_members` of that user.

## 7. Frontend conventions

- Svelte 5 runes only (`$state`, `$derived`, `$effect`, `$props`). No stores, no
  `export let`, no `$:`.
- One `src/lib/api/<domain>.ts` per backend domain, exporting typed functions plus
  the domain types. Components never call `fetch` directly.
- Server state is not duplicated into global stores. Reload the affected query after
  a mutation; keep it simple.
- Tailwind utility classes inline. Extract to `src/lib/ui/` only after the third
  repetition.
- Routes: `/login`, `/setup`, `/invite/[token]`, `/` (today), `/tasks`, `/tasks/[id]`,
  `/shopping`, `/shopping/[id]`, `/meals`, `/subjects`, `/settings`.

## 8. Session workflow

1. Read `AGENTS.md`, `SPEC.md`, and the milestone brief named in your task.
2. Work on one milestone per branch: `feat/m<n>-<slug>`.
3. Build vertical slices: migration -> query -> handler -> test -> UI. Each slice
   must be usable and tested before moving on.
4. Before declaring done: run `make check`, tick the checklist in the milestone
   file, and leave the handoff block up to date.
5. If you must deviate from `SPEC.md`, add `docs/decisions/NNNN-<slug>.md` with
   Context / Decision / Consequences (10 lines max).
6. Commit in small logical units. Message format:
   `m1: add occurrence materialization job`.

## 9. Definition of Done

- [ ] `make check` passes
- [ ] new migration added and `make sqlc` regenerated + committed
- [ ] endpoint covered by `httptest` (happy path + failure)
- [ ] UI verified at 375px and 1280px
- [ ] empty / loading / error states handled
- [ ] no `household_id` read from the request (R1)
- [ ] milestone checklist updated; handoff block current
- [ ] no debug prints, dead code or commented-out blocks

## 10. Things that will get your work rejected

- Using an ORM, a component library, or a state-management library.
- Writing `SELECT *` without a `WHERE household_id = $1`.
- Decoding JSON into a map instead of a typed struct.
- Adding a migration that rewrites a previous one.
- Shipping a UI screen without an empty state.
- Editing this file's rules without a decision recorded in `docs/decisions/`.