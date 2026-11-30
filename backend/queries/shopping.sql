-- name: CreateShoppingList :one
INSERT INTO shopping_lists (id, household_id, name, status, created_by)
VALUES (sqlc.arg(id), sqlc.arg(household_id), sqlc.arg(name), 'open', sqlc.arg(created_by))
RETURNING *;

-- name: GetShoppingList :one
SELECT * FROM shopping_lists
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- name: ListShoppingLists :many
SELECT l.id,
       l.household_id,
       l.name,
       l.status,
       l.created_by,
       l.archived_at,
       l.created_at,
       count(i.id)::int AS item_count,
       (count(i.id) FILTER (WHERE i.checked_at IS NOT NULL))::int AS checked_count
FROM shopping_lists l
LEFT JOIN shopping_items i ON i.list_id = l.id
WHERE l.household_id = sqlc.arg(household_id)
  AND l.status = COALESCE(sqlc.narg(status), l.status)
GROUP BY l.id
ORDER BY l.created_at DESC, l.id DESC;

-- name: GetShoppingListStats :one
SELECT count(i.id)::int AS item_count,
       (count(i.id) FILTER (WHERE i.checked_at IS NOT NULL))::int AS checked_count
FROM shopping_items i
WHERE i.household_id = sqlc.arg(household_id) AND i.list_id = sqlc.arg(list_id);

-- name: UpdateShoppingList :execrows
UPDATE shopping_lists
SET name        = sqlc.arg(name),
    status      = sqlc.arg(status),
    archived_at = sqlc.narg(archived_at)
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- name: DeleteShoppingList :execrows
DELETE FROM shopping_lists
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- name: CountShoppingItems :one
SELECT count(*) FROM shopping_items
WHERE household_id = sqlc.arg(household_id) AND list_id = sqlc.arg(list_id);

-- name: CreateShoppingItem :one
INSERT INTO shopping_items (
    id, household_id, list_id, name, quantity, quantity_value, unit, category, position, created_by
)
VALUES (
    sqlc.arg(id),
    sqlc.arg(household_id),
    sqlc.arg(list_id),
    sqlc.arg(name),
    sqlc.narg(quantity),
    sqlc.narg(quantity_value),
    sqlc.narg(unit),
    sqlc.narg(category),
    (
        SELECT COALESCE(max(position) + 1, 0)
        FROM shopping_items
        WHERE list_id = sqlc.arg(list_id) AND household_id = sqlc.arg(household_id)
    ),
    sqlc.arg(created_by)
)
RETURNING id;

-- Unchecked items come first, then the cart group in insertion order.
-- name: ListShoppingItems :many
SELECT i.id,
       i.household_id,
       i.list_id,
       i.name,
       i.quantity,
       i.quantity_value,
       i.unit,
       i.category,
       i.position,
       i.checked_by,
       i.checked_at,
       i.created_by,
       i.created_at,
       c.display_name AS created_by_name,
       k.display_name AS checked_by_name
FROM shopping_items i
LEFT JOIN users c ON c.id = i.created_by
LEFT JOIN users k ON k.id = i.checked_by
WHERE i.household_id = sqlc.arg(household_id)
  AND i.list_id = sqlc.arg(list_id)
ORDER BY (i.checked_at IS NOT NULL), i.position, i.created_at;

-- name: GetShoppingItem :one
SELECT i.id,
       i.household_id,
       i.list_id,
       i.name,
       i.quantity,
       i.quantity_value,
       i.unit,
       i.category,
       i.position,
       i.checked_by,
       i.checked_at,
       i.created_by,
       i.created_at,
       c.display_name AS created_by_name,
       k.display_name AS checked_by_name
FROM shopping_items i
LEFT JOIN users c ON c.id = i.created_by
LEFT JOIN users k ON k.id = i.checked_by
WHERE i.household_id = sqlc.arg(household_id) AND i.id = sqlc.arg(id);

-- name: UpdateShoppingItem :execrows
UPDATE shopping_items
SET name           = sqlc.arg(name),
    quantity       = sqlc.narg(quantity),
    quantity_value = sqlc.narg(quantity_value),
    unit           = sqlc.narg(unit),
    category       = sqlc.narg(category),
    position       = sqlc.arg(position)
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- name: ListCheckedShoppingItems :many
SELECT id, name, quantity_value, unit, category
FROM shopping_items
WHERE household_id = sqlc.arg(household_id)
  AND list_id = sqlc.arg(list_id)
  AND checked_at IS NOT NULL
ORDER BY position, created_at;

-- Used by "acabou" so the same product is not added twice to the open list.
-- name: FindUncheckedShoppingItemByName :one
SELECT id
FROM shopping_items
WHERE household_id = sqlc.arg(household_id)
  AND list_id = sqlc.arg(list_id)
  AND checked_at IS NULL
  AND lower(btrim(name)) = lower(btrim(sqlc.arg(name)))
ORDER BY created_at
LIMIT 1;

-- name: DeleteShoppingItem :execrows
DELETE FROM shopping_items
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- Checking is conditional so an already checked item keeps its original
-- checked_by/checked_at (idempotent, M2-shopping.md).
-- name: CheckShoppingItem :execrows
UPDATE shopping_items
SET checked_by = sqlc.arg(checked_by),
    checked_at = sqlc.arg(checked_at)
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id) AND checked_at IS NULL;

-- name: UncheckShoppingItem :execrows
UPDATE shopping_items
SET checked_by = NULL,
    checked_at = NULL
WHERE household_id = sqlc.arg(household_id) AND id = sqlc.arg(id);

-- clear-checked discards the cart contents; the list is ready to be reused or
-- archived (docs/milestones/M2-shopping.md).
-- name: ClearCheckedShoppingItems :execrows
DELETE FROM shopping_items
WHERE household_id = sqlc.arg(household_id)
  AND list_id = sqlc.arg(list_id)
  AND checked_at IS NOT NULL;
