# casa-rotinas

Self-hosted household routine manager for two people. Recurring chores, shopping
lists, home maintenance, health/pet care and a weekly meal plan — on a phone,
on your own machine, no subscription.

Interface in Brazilian Portuguese. Code and docs in English.

## Status

Pre-alpha. The specification and milestone briefs are written; implementation
starts at M0.

## Documents

| File | Purpose |
| --- | --- |
| [`SPEC.md`](SPEC.md) | Product spec: domains, data model, API surface, non-goals |
| [`AGENTS.md`](AGENTS.md) | Engineering contract for agents and humans (hard rules, commands, DoD) |
| [`docs/milestones/`](docs/milestones) | One self-contained brief per milestone |
| [`docs/decisions/`](docs/decisions) | Short ADRs when we deviate from the spec |

## Milestones

| # | Scope | Branch |
| --- | --- | --- |
| [M0](docs/milestones/M0-foundation.md) | Foundation: compose, migrations, auth, household, SPA shell | `feat/m0-foundation` |
| [M1](docs/milestones/M1-tasks.md) | Tasks, RRULE recurrence, Today screen | `feat/m1-tasks` |
| [M2](docs/milestones/M2-shopping.md) | Shopping lists | `feat/m2-shopping` |
| [M3](docs/milestones/M3-maintenance-health.md) | Subjects, maintenance, health/pets | `feat/m3-subjects` |
| [M4](docs/milestones/M4-meals.md) | Recipes and weekly meal plan | `feat/m4-meals` |
| [M5](docs/milestones/M5-polish.md) | PWA, backup, export, audit | `feat/m5-polish` |

Finances are planned for v2, after the MVP has seen real use.

## Working with an agent

Start a session with:

> Read AGENTS.md, SPEC.md and docs/milestones/M0-foundation.md, then implement M0
> on branch feat/m0-foundation.

Each milestone file ends with a ready-to-paste handoff prompt and does not require
context from previous sessions.

## Stack

Go + PostgreSQL + SvelteKit (SPA), shipped as a single binary with the frontend
embedded. PostgreSQL runs in Docker Compose.

## License

To be decided before the first public release.