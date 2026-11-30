-- name: CreateInvitation :one
INSERT INTO invitations (id, household_id, email, token_hash, invited_by, expires_at)
VALUES (sqlc.arg(id), sqlc.arg(household_id), sqlc.arg(email), sqlc.arg(token_hash),
        sqlc.arg(invited_by), sqlc.arg(expires_at))
RETURNING *;

-- name: GetInvitationByTokenHash :one
SELECT i.id,
       i.household_id,
       i.email,
       i.expires_at,
       i.accepted_at,
       i.created_at,
       h.name  AS household_name,
       h.timezone AS household_timezone,
       u.display_name AS invited_by_name
FROM invitations i
JOIN households h ON h.id = i.household_id
JOIN users u ON u.id = i.invited_by
WHERE i.token_hash = sqlc.arg(token_hash)
  AND i.accepted_at IS NULL
  AND i.expires_at > now();

-- name: AcceptInvitation :exec
UPDATE invitations SET accepted_at = now() WHERE id = sqlc.arg(id);

-- name: GetPendingInvitationForEmail :one
SELECT * FROM invitations
WHERE household_id = sqlc.arg(household_id)
  AND lower(email) = lower(sqlc.arg(email)::text)
  AND accepted_at IS NULL
  AND expires_at > now()
ORDER BY created_at DESC
LIMIT 1;