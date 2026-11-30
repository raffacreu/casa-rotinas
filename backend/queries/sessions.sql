-- name: CreateSession :one
INSERT INTO sessions (id, user_id, token_hash, user_agent, expires_at)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(token_hash), sqlc.arg(user_agent), sqlc.arg(expires_at))
RETURNING *;

-- name: GetSessionByTokenHash :one
SELECT s.id,
       s.user_id,
       s.expires_at,
       s.last_seen_at,
       u.email,
       u.display_name,
       hm.household_id,
       hm.role,
       h.name     AS household_name,
       h.timezone AS household_timezone
FROM sessions s
JOIN users u ON u.id = s.user_id
JOIN household_members hm ON hm.user_id = u.id
JOIN households h ON h.id = hm.household_id
WHERE s.token_hash = sqlc.arg(token_hash)
  AND s.expires_at > now();

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = now() WHERE id = sqlc.arg(id);

-- name: DeleteSession :exec
DELETE FROM sessions WHERE id = sqlc.arg(id);

-- name: DeleteExpiredSessions :execrows
DELETE FROM sessions WHERE expires_at < now();
-- Revokes every session of a user. keep_session_id preserves one session, which
-- is how a password change avoids logging the caller out.
-- name: DeleteSessionsByUser :execrows
DELETE FROM sessions
WHERE user_id = sqlc.arg(user_id)
  AND (sqlc.narg(keep_session_id)::uuid IS NULL OR id <> sqlc.narg(keep_session_id)::uuid);
