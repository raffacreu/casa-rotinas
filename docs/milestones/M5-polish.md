# M5 — Polish, PWA and data safety

**Branch:** `feat/m5-polish`
**Depends on:** M0–M4.
**Read first:** `AGENTS.md`, `SPEC.md` §2 (goals), §9.

## Goal

Ship it. The app must feel native on a phone, survive a household that only
remembers to back up once a month, and be understandable by whoever reads the
README six months from now.

This milestone is a checklist, not a feature. Resist adding anything else.

## Scope

In:

- PWA: manifest, icons, service worker with an app-shell cache.
- Offline **read** of the last-loaded lists (no offline mutations).
- `make backup` / `make restore` hardening + a documented cron example.
- JSON export per household.
- Seed data (`make seed`) that produces a believable demo house.
- Empty-state and accessibility audit across every screen.
- Performance pass: Today under 300 KB JS on first load (gzip), LCP < 2s on LAN.
- README rewrite: what it is, screenshots-free quickstart, backup/restore.

Out: new domains, finances, notifications, i18n, dark-mode theming (unless the
audit finds contrast failures — fix contrast, do not build a theme system).

## Deliverables

**PWA**

- `web/static/manifest.webmanifest`: name `casa-rotinas`, `display: standalone`,
  `theme_color` matching the header, 192/512 icons + maskable variant.
- Service worker via `vite-plugin-pwa` in `generateSW` mode:
  - precache the app shell and hashed assets;
  - navigation requests: network-first, fall back to cached shell;
  - `/api/v1/*`: network-only, never cached (data must not go stale silently);
  - an "offline" badge in the shell when `navigator.onLine === false`.
- Install prompt is not implemented; just make it installable.

**Backup / restore**

- `make backup` -> `backups/casa-YYYYMMDD-HHMMSS.sql.gz` (pg_dump, custom format
  or plain gzip; pick one and document it).
- `make restore file=backups/x.sql.gz` -> refuses to run without
  `CONFIRM=yes`.
- `docs/backup.md`: a 5-line cron example and the restore drill.

**Export**

- `GET /api/v1/export` -> one JSON document with household, members (no password
  hashes, no session data), subjects, tasks, occurrences, shopping lists/items,
  recipes and meal plan. `Content-Disposition: attachment`.
- Button in `/settings` -> "Exportar dados".

**Seed**

- `make seed` creates household `Casa Demo`, two members
  (`ana@example.com` / `bia@example.com`, password `demo1234`), 6 chores, 2
  appliances with maintenance history, 1 pet with vaccines, a shopping list and a
  week of meals. Idempotent: refuses if the demo household already exists.

## Audit checklist

- [ ] every screen: empty, loading and error state present and honest
- [ ] every input has a label; every icon button has `aria-label`
- [ ] focus visible on every interactive element; modals trap focus, close on Esc
- [ ] contrast >= 4.5:1 for body text, >= 3:1 for large text
- [ ] all tap targets >= 44×44 px at 375px width
- [ ] no layout shift on the Today screen while loading (skeleton, fixed height)
- [ ] `prefers-reduced-motion` respected
- [ ] no horizontal scroll at 320px
- [ ] Lighthouse mobile >= 90 performance, 100 accessibility, PWA installable

## Verification

1. Install the PWA on a phone, open it offline -> shell loads, an "offline" badge
   is visible, the last Today data is readable but actions are disabled.
2. `make backup`, drop the DB, `make restore file=... CONFIRM=yes` -> data back.
3. `GET /api/v1/export` contains no `password_hash` and no `token`.
4. `make seed` on a clean DB -> demo household usable; running it again exits 1
   with a clear message.
5. Lighthouse mobile run recorded in the PR description.
6. `make check` green.

## Checklist

- [ ] manifest + icons + service worker, installable
- [ ] offline badge and disabled mutations while offline
- [ ] backup/restore targets + `docs/backup.md`
- [ ] `/api/v1/export` + settings button
- [ ] `make seed` idempotent with demo data
- [ ] audit checklist complete
- [ ] performance numbers recorded
- [ ] README rewritten
- [ ] `make check` green

## Handoff

```
Implement milestone M5 of casa-rotinas. Read AGENTS.md, SPEC.md §2 and §9, and
docs/milestones/M5-polish.md. M0-M4 are done and the app is feature-complete.
This milestone is polish, PWA, backup and audit only — no new domains.
Work on branch feat/m5-polish. Run `make check`, update the checklist, and
record the Lighthouse numbers in the PR.
```

End of MVP. Next: v2 (finances), to be specced when the MVP has a month of real
use.