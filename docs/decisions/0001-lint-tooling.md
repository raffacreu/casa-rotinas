# 0001 — Lint tooling: svelte-check instead of eslint

**Status:** accepted
**Date:** 2026-11-30
**Milestone:** M0

## Context

`AGENTS.md` §4 promised `make lint` running gofmt, go vet, svelte-check and
eslint. Setting up eslint means a flat config plus the TypeScript and Svelte
plugins — five dependencies and a config surface that breaks on every SvelteKit
and Vite major. svelte-check already type-checks `.svelte`, `.ts` and the config
files, which is what actually catches agent mistakes.

## Decision

`make lint` runs `gofmt -l`, `go vet ./...` and `svelte-check --fail-on-warnings`.
No eslint in the MVP. Revisit at M5.

## Consequences

Type errors block the build; style issues do not. Formatting of `.ts` and
`.svelte` files is manual, so reviews will see occasional whitespace diffs.
Adding eslint later is additive and breaks nothing.