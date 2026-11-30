-- name: AddMember :exec
INSERT INTO household_members (household_id, user_id, role)
VALUES (sqlc.arg(household_id), sqlc.arg(user_id), sqlc.arg(role));

-- name: GetMembership :one
SELECT hm.household_id,
       hm.role,
       h.name     AS household_name,
       h.timezone AS household_timezone
FROM household_members hm
JOIN households h ON h.id = hm.household_id
WHERE hm.user_id = sqlc.arg(user_id);

-- name: ListMembers :many
SELECT u.id, u.display_name, u.email, hm.role, hm.joined_at
FROM household_members hm
JOIN users u ON u.id = hm.user_id
WHERE hm.household_id = sqlc.arg(household_id)
ORDER BY hm.joined_at, u.display_name;