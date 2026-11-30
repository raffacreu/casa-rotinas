-- name: CountUsers :one
SELECT count(*)::bigint AS count FROM users;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE lower(email) = lower(sqlc.arg(email)::text);

-- name: GetUserByID :one
SELECT * FROM users WHERE id = sqlc.arg(id);

-- name: CreateUser :one
INSERT INTO users (id, email, password_hash, display_name)
VALUES (sqlc.arg(id), sqlc.arg(email), sqlc.arg(password_hash), sqlc.arg(display_name))
RETURNING *;
-- name: UpdateUserPassword :exec
UPDATE users
SET password_hash = sqlc.arg(password_hash),
    updated_at    = now()
WHERE id = sqlc.arg(id);
