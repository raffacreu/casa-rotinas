-- name: CreateHousehold :one
INSERT INTO households (id, name, timezone)
VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(timezone))
RETURNING *;

-- name: GetHousehold :one
SELECT * FROM households WHERE id = sqlc.arg(id);

-- name: UpdateHousehold :one
UPDATE households
SET name     = COALESCE(sqlc.narg('name'), name),
    timezone = COALESCE(sqlc.narg('timezone'), timezone)
WHERE id = sqlc.arg(id)
RETURNING *;