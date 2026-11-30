-- name: InsertOccurrence :execrows
INSERT INTO task_occurrences (id, household_id, task_id, due_on)
VALUES (sqlc.arg(id), sqlc.arg(household_id), sqlc.arg(task_id), sqlc.arg(due_on))
ON CONFLICT (task_id, due_on) DO NOTHING;

-- name: CountOccurrencesByTask :one
SELECT count(*) FROM task_occurrences WHERE task_id = sqlc.arg(task_id);

-- Only future pending occurrences are disposable; past and handled ones are history.
-- name: DeleteFuturePendingOccurrences :execrows
DELETE FROM task_occurrences
WHERE household_id = sqlc.arg(household_id)
  AND task_id = sqlc.arg(task_id)
  AND status = 'pending'
  AND due_on >= sqlc.arg(from_due_on);

-- name: ListOccurrences :many
SELECT o.id,
       o.task_id,
       o.due_on,
       o.status,
       o.completed_at,
       o.note,
       t.title         AS task_title,
       t.category      AS task_category,
       t.due_time      AS task_due_time,
       s.id            AS subject_id,
       s.name          AS subject_name,
       a.id            AS assignee_id,
       a.display_name  AS assignee_name,
       c.id            AS completed_by_id,
       c.display_name  AS completed_by_name
FROM task_occurrences o
JOIN tasks t ON t.id = o.task_id
LEFT JOIN subjects s ON s.id = t.subject_id
LEFT JOIN users a ON a.id = t.assignee_id
LEFT JOIN users c ON c.id = o.completed_by
WHERE o.household_id = sqlc.arg(household_id)
  AND o.due_on >= sqlc.arg(from_due_on)
  AND o.due_on <= sqlc.arg(to_due_on)
  AND o.status = COALESCE(sqlc.narg(status), o.status)
ORDER BY o.due_on, t.title;

-- name: ListOccurrencesByTask :many
SELECT o.id,
       o.task_id,
       o.due_on,
       o.status,
       o.completed_at,
       o.note,
       c.id           AS completed_by_id,
       c.display_name AS completed_by_name
FROM task_occurrences o
LEFT JOIN users c ON c.id = o.completed_by
WHERE o.household_id = sqlc.arg(household_id)
  AND o.task_id = sqlc.arg(task_id)
  AND o.due_on >= sqlc.arg(from_due_on)
  AND o.due_on <= sqlc.arg(to_due_on)
ORDER BY o.due_on DESC;

-- name: GetOccurrence :one
SELECT * FROM task_occurrences
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- name: CompleteOccurrence :one
UPDATE task_occurrences
SET status       = 'done',
    completed_by = sqlc.arg(completed_by),
    completed_at = now(),
    note         = sqlc.arg(note)
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: SkipOccurrence :one
UPDATE task_occurrences
SET status       = 'skipped',
    completed_by = sqlc.arg(completed_by),
    completed_at = now(),
    note         = sqlc.arg(note)
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id)
RETURNING *;

-- name: ReopenOccurrence :one
UPDATE task_occurrences
SET status       = 'pending',
    completed_by = NULL,
    completed_at = NULL,
    note         = ''
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id)
RETURNING *;
