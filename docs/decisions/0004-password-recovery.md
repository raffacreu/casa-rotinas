# 0004 — Password change and recovery without e-mail

**Status:** accepted
**Date:** 2026-11-30
**Milestone:** post-M1 gap

## Context

`SPEC.md` §3 rules out e-mail, so "forgot my password" cannot use a link. Until
now the app had no password change at all: a member who forgot it, or wanted to
rotate it, had no path. The deployment is LAN-only and self-hosted, and whoever
runs the server already has database access.

## Decision

Three paths: a self-service change that requires the current password (revokes the
other sessions, keeps the current one); an owner-generated temporary password for
another member, shown exactly once (revokes all of that member's sessions); and
`casa-rotinas passwd --email`, also exposed as `make passwd`, which needs only
`DATABASE_URL`. No unauthenticated reset endpoint, no e-mail, no 2FA.

## Consequences

Recovery always needs a live session or shell access to the server — that is the
real trust boundary here. The owner can take over a member's account by resetting
the password; acceptable for a two-person household and recorded here. There is no
"must change on next login": the member is expected to change the temporary
password in Ajustes. A public reset flow would need e-mail plus a token table and
is out of scope for the MVP.
