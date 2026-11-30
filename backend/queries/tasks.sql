-- name: CreateTask :one
INSERT INTO tasks (
    id, household_id, title, notes, category, assignee_id, subject_id, rrule, dtstart, due_time, created_by
)
VALUES (
    sqlc.arg(id),
    sqlc.arg(household_id),
    sqlc.arg(title),
    sqlc.arg(notes),
    sqlc.arg(category),
    sqlc.narg(assignee_id),
    sqlc.narg(subject_id),
    sqlc.narg(rrule),
    sqlc.arg(dtstart),
    sqlc.narg(due_time),
    sqlc.arg(created_by)
)
RETURNING *;

-- name: GetTask :one
SELECT sqlc.embed(t),
       s.name         AS subject_name,
       a.display_name AS assignee_name
FROM tasks t
LEFT JOIN subjects s ON s.id = t.subject_id
LEFT JOIN users a ON a.id = t.assignee_id
WHERE t.household_id = sqlc.arg(household_id) AND t.id = sqlc.arg(id);

-- name: ListTasks :many
SELECT sqlc.embed(t),
       s.name         AS subject_name,
       a.display_name AS assignee_name
FROM tasks t
LEFT JOIN subjects s ON s.id = t.subject_id
LEFT JOIN users a ON a.id = t.assignee_id
WHERE t.household_id = sqlc.arg(household_id)
  AND t.category = COALESCE(sqlc.narg(category), t.category)
  AND t.active = COALESCE(sqlc.narg(active), t.active)
  AND (sqlc.narg(subject_id)::uuid IS NULL OR t.subject_id = sqlc.narg(subject_id)::uuid)
ORDER BY t.category, t.title;

-- name: UpdateTask :execrows
UPDATE tasks
SET title       = sqlc.arg(title),
    notes       = sqlc.arg(notes),
    category    = sqlc.arg(category),
    assignee_id = sqlc.narg(assignee_id),
    subject_id  = sqlc.narg(subject_id),
    rrule       = sqlc.narg(rrule),
    dtstart     = sqlc.arg(dtstart),
    due_time    = sqlc.narg(due_time)
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- Deleting a task is a soft delete: occurrences are history (SPEC.md §7).
-- name: DeactivateTask :execrows
UPDATE tasks SET active = false
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- name: ListActiveTasksForHousehold :many
SELECT id, household_id, rrule, dtstart FROM tasks
WHERE household_id = sqlc.arg(household_id) AND active
ORDER BY dtstart, id;

-- name: GetTaskForGeneration :one
SELECT id, household_id, rrule, dtstart, active FROM tasks
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);
