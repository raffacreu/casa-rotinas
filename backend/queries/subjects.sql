-- M1 only needs to know whether a subject belongs to the household; subjects
-- CRUD is M3 (docs/milestones/M1-tasks.md).
-- name: SubjectInHousehold :one
SELECT EXISTS (
    SELECT 1 FROM subjects
    WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id)
);
