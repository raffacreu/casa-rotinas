-- name: CreateHousehold :one
INSERT INTO households (id, name, timezone)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(timezone))
RETURNING *;

-- name: GetHousehold :one
SELECT * FROM households WHERE id = sqlc.arg(id);

-- ListHouseholds feeds the occurrence materialization job, which works across
-- every tenant on purpose. It never runs on a request path (AGENTS.md R1).
-- name: ListHouseholds :many
SELECT * FROM households ORDER BY created_at;

-- name: UpdateHousehold :one
UPDATE households
SET name     = COALESCE(sqlc.narg('name'), name),
    timezone = COALESCE(sqlc.narg('timezone'), timezone)
WHERE id = sqlc.arg(id)
RETURNING *;