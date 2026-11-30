-- +goose Up
-- +goose StatementBegin
CREATE TABLE shopping_lists (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (length(trim(name)) > 0),
    status       text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'archived')),
    created_by   uuid NOT NULL REFERENCES users (id),
    archived_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

CREATE INDEX shopping_lists_hh_status_idx ON shopping_lists (household_id, status);

-- +goose StatementBegin
CREATE TABLE shopping_items (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    list_id      uuid NOT NULL REFERENCES shopping_lists (id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (length(trim(name)) > 0),
    quantity     text,
    category     text CHECK (
        category IN (
            'hortifruti', 'açougue', 'padaria', 'mercearia',
            'limpeza', 'higiene', 'pet', 'outros'
        )
    ),
    position     integer NOT NULL DEFAULT 0 CHECK (position >= 0),
    checked_by   uuid REFERENCES users (id) ON DELETE SET NULL,
    checked_at   timestamptz,
    created_by   uuid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

CREATE INDEX shopping_items_list_position_idx ON shopping_items (list_id, position);

-- +goose Down
DROP TABLE shopping_items;
DROP TABLE shopping_lists;
