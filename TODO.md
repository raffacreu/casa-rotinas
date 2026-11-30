# TODO

Living tracker for the current work. One line per milestone; the granular,
authoritative checklist lives in the matching brief under `docs/milestones/`.

## Now

- [x] **M0 — Foundation** · branch `feat/m0-foundation` · done 2026-11-30
  - [x] compose, Makefile, Dockerfile, `.env.example`, `.dockerignore`
  - [x] migration `0001_init` + sqlc wired and generating
  - [x] `httpx`: problem+json, JSON binding, request id, logging, recover, CSRF, security headers
  - [x] Argon2id, sessions, invitations, first-run setup
  - [x] household read/update with member list
  - [x] SPA: setup, login, invite, today placeholder, settings
  - [x] responsive shell (bottom tabs at 375px, top nav at 1280px)
  - [x] httptest coverage for every endpoint + password/CSRF unit tests
  - [x] `make check` green, binary smoke-tested, `make backup` verified

## Next

- [ ] **M1 — Tasks, recurrence and Today** · branch `feat/m1-tasks`
  - [x] migration `0002_tasks`: `subjects` (schema only), `tasks`, `task_occurrences` + indexes
  - [x] RRULE parse/validate/expand in Go (reject sub-daily and exploding rules)
  - [x] occurrence materialization job (generator + `SyncTask`; idempotent, concurrency-safe)
  - [x] generator wired on boot + every 6h in `main.go`
  - [x] task CRUD endpoints
  - [x] occurrence endpoints + `complete` / `skip` / `reopen`
  - [ ] `web/src/lib/rrule.ts` build + `humanize` in pt-BR, unit-tested
  - [ ] `web/src/lib/dates.ts` calendar helpers (R13)
  - [ ] `RecurrenceBuilder.svelte` in the task form
  - [ ] Today screen: Atrasadas / Hoje / Próximos 7 dias, optimistic complete
  - [ ] task list, task form, history
  - [ ] `make check` green

## Backlog

- [ ] M2 — shopping lists
- [ ] M3 — subjects, maintenance, health/pets
- [ ] M4 — recipes and weekly meal plan
- [ ] M5 — PWA, backup/restore, export, audit
- [ ] v2 — finances