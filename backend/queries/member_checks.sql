-- name: IsHouseholdMember :one
SELECT EXISTS (
    SELECT 1 FROM household_members
    WHERE household_id = sqlc.arg(household_id) AND user_id = sqlc.arg(user_id)
);
