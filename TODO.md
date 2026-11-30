# TODO

Living tracker for the current work. One line per milestone; the granular,
authoritative checklist lives in the matching brief under `docs/milestones/`.

## Now

_Nada em andamento. Próximo: M2.5 (estoque)._

## Next

- [ ] **M2.5 — Estoque (inventário)** · branch `feat/inventory` (brief a criar em `docs/milestones/M2.5-inventory.md`)
  - [ ] migração `0004_inventory`: `inventory_items`, `inventory_movements`, `quantity_value`/`unit` em `shopping_items`
  - [ ] CRUD + `consume` / `adjust` / `finish` + `checkout` compras→estoque
  - [ ] `/inventory`: busca, local, "acabando"/"sem estoque", histórico de movimentos
  - [ ] nav de 5 abas; "Guardar no estoque" em `/shopping/[id]`
  - [ ] ADR 0006 + SPEC §6/§7/§8 + seed/export do M5

- [ ] M3 — subjects, maintenance, health/pets
- [ ] M4 — recipes and weekly meal plan
- [ ] M5 — PWA, backup/restore, export, audit
- [ ] v2 — finances

## Débitos e lacunas conhecidas

- [ ] rate limit de login por IP (SPEC §9) — lacuna do M0, nunca implementado
- [ ] ocorrência de manutenção pulada deve continuar visível como atrasada (SPEC §11) — M3
- [ ] `tasks.due_time`: API aceita/retorna, mas o form do M1 não tem campo de hora
- [ ] filtro por responsável na lista de tarefas (o brief do M1 cita, a API não tem)
- [ ] `make db-shell` + `docs/queries.sql` com as consultas de inspeção (DX, opcional)
- [ ] seed/export do M5 precisam incluir `inventory_items`/`inventory_movements` — concluir no M2.5

## Done

- [x] **M2 — Shopping lists** · branch `feat/m2-shopping` · done 2026-11-30
  - [x] branch criada a partir da `main` (main limpa em `cf24da4`)
  - [x] migration `0003_shopping`: `shopping_lists`, `shopping_items` (category com CHECK) + 2 índices
  - [x] queries `shopping.sql` + `make sqlc` regenerado
  - [x] lists: `GET` (open|archived|all), `GET /{id}`, `POST`, `PATCH` (name/status), `DELETE` (409 se tiver itens)
  - [x] items: `GET`, `POST` (position = max+1), `PATCH`, `DELETE`
  - [x] `check` idempotente, `uncheck`, `clear-checked` (apaga os marcados, ADR 0005)
  - [x] archive/desarquive + lista aberta mais recente como padrão
  - [x] rotas no `server.go` + relógio injetado para `checked_at`
  - [x] polling: focus + `visibilitychange` + 15s, limpo no unmount (sem SSE)
  - [x] `web/src/lib/api/shopping.ts`, helper de polling e helper de checklist testado
  - [x] `/shopping` e `/shopping/[id]`: quick add fixo, contador `7 de 12`, grupo "no carrinho", chips-filtro
  - [x] `/shopping?status=archived` e "Nova lista"
  - [x] estados vazio/carregando/erro; layout conferido a 375px e 1280px
  - [x] httptest por endpoint (feliz + falha), isolamento entre casas, dois membros
  - [x] `make check` verde e `make build` ok
  - [x] merge na `main` + push
  - [ ] passada visual em browser real (estrutura conferida; só falta olhar)

- [x] **Password change and recovery** · branch `feat/password` · done 2026-11-30
  - [x] trocar a própria senha em Ajustes (encerra as outras sessões)
  - [x] dono gera senha temporária para outro membro, mostrada uma vez
  - [x] `make passwd email=...` para quem está trancado (ADR 0004)

- [x] **M1 — Tasks, recurrence and Today** · branch `feat/m1-tasks` · done 2026-11-30
  - [x] migration `0002_tasks`: `subjects` (schema only), `tasks`, `task_occurrences` + indexes
  - [x] RRULE parse/validate/expand in Go (reject sub-daily and exploding rules)
  - [x] occurrence materialization job (generator + `SyncTask`; idempotent, concurrency-safe)
  - [x] generator wired on boot + every 6h in `main.go`
  - [x] task CRUD endpoints
  - [x] occurrence endpoints + `complete` / `skip` / `reopen`
  - [x] `web/src/lib/rrule.ts` build + `humanize` in pt-BR, unit-tested
  - [x] `web/src/lib/dates.ts` calendar helpers (R13)
  - [x] `RecurrenceBuilder.svelte` in the task form
  - [x] Today screen: Atrasadas / Hoje / Próximos 7 dias, optimistic complete
  - [x] task list, task form, history
  - [x] skip with a reason from Today and reopen from the history
  - [x] `make check` green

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
