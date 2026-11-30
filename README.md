# casa-rotinas

Self-hosted household routine manager for two people. Recurring chores, shopping
lists, home maintenance, health/pet care and a weekly meal plan — on a phone,
on your own machine, no subscription.

Interface in Brazilian Portuguese. Code and docs in English.

## Status

**M1 done.** Foundation, authentication, household, tasks with RRULE recurrence,
the Today screen and complete/skip/reopen work end to end. Shopping (M2) is next.

## Quickstart

Prerequisites: Go 1.24+, Node 22+, Docker.

```bash
cp .env.example .env          # then set SESSION_SECRET (openssl rand -base64 48)
make db                       # starts Postgres on :5432
make dev                      # API on :8080, web with hot reload on :5173
```

Open <http://localhost:5173>. The first visit redirects to `/setup`, where you
create the household and its owner. Invite the second person from **Ajustes**.

`make dev` reads `.env` but honours an exported `DATABASE_URL`, which is handy to
try another database without editing the file:

```bash
DATABASE_URL="postgres://casa:casa@localhost:5432/casa_m1?sslmode=disable" make dev
```

Single binary (production-ish, SPA embedded):

```bash
make up                       # docker compose up --build
```

## Commands

```bash
make help                     # list every target
make check                    # lint + tests; required before saying "done"
make migrate                  # apply pending migrations
make sqlc                     # regenerate typed queries after editing SQL
make build                    # SPA + binary into ./bin
make backup                   # pg_dump into ./backups
make passwd email=you@x.com   # reset a password from the shell
```

The API applies pending migrations on startup, so `make migrate` is only needed
when you want the schema without booting the server.

## Forgot the password

There is no e-mail delivery, so recovery is either a live session or shell access
to the server.

- Logged in: **Ajustes → Senha** changes your own password and logs out your other
  devices. The owner can also generate a one-time temporary password for the other
  member under **Ajustes → Membros**.
- Locked out: run the binary's recovery command on the server. It reads the new
  password from stdin, so it never lands in the shell history:

```bash
make passwd email=you@example.com
```

## Documents

| File | Purpose |
| --- | --- |
| [`SPEC.md`](SPEC.md) | Product spec: domains, data model, API surface, non-goals |
| [`AGENTS.md`](AGENTS.md) | Engineering contract for agents and humans (hard rules, commands, DoD) |
| [`docs/milestones/`](docs/milestones) | One self-contained brief per milestone |
| [`docs/decisions/`](docs/decisions) | Short ADRs when we deviate from the spec |

## Milestones

| # | Scope | Branch | Status |
| --- | --- | --- | --- |
| [M0](docs/milestones/M0-foundation.md) | Foundation: compose, migrations, auth, household, SPA shell | `feat/m0-foundation` | done |
| [M1](docs/milestones/M1-tasks.md) | Tasks, RRULE recurrence, Today screen | `feat/m1-tasks` | done |
| [M2](docs/milestones/M2-shopping.md) | Shopping lists | `feat/m2-shopping` | next |
| [M3](docs/milestones/M3-maintenance-health.md) | Subjects, maintenance, health/pets | `feat/m3-subjects` | — |
| [M4](docs/milestones/M4-meals.md) | Recipes and weekly meal plan | `feat/m4-meals` | — |
| [M5](docs/milestones/M5-polish.md) | PWA, backup, export, audit | `feat/m5-polish` | — |

Finances are planned for v2, after the MVP has seen real use.

## Working with an agent

Start a session with:

> Read AGENTS.md, SPEC.md and docs/milestones/M2-shopping.md, then implement M2 on
> branch feat/m2-shopping.

Each milestone file ends with a ready-to-paste handoff prompt and does not require
context from previous sessions.

## Stack

Go + PostgreSQL + SvelteKit (SPA), shipped as a single binary with the frontend
embedded. PostgreSQL runs in Docker Compose.

## License

To be decided before the first public release.