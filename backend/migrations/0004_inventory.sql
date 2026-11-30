-- +goose Up
-- +goose StatementBegin
CREATE TABLE inventory_items (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (length(trim(name)) > 0),
    category     text CHECK (
        category IN (
            'hortifruti', 'açougue', 'padaria', 'mercearia',
            'limpeza', 'higiene', 'pet', 'outros'
        )
    ),
    quantity     numeric(12,3) NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    unit         text NOT NULL DEFAULT 'un' CHECK (
        unit IN ('un', 'kg', 'g', 'l', 'ml', 'pack', 'cx')
    ),
    location     text CHECK (
        location IN ('pantry', 'fridge', 'freezer', 'other')
    ),
    min_quantity numeric(12,3) CHECK (min_quantity IS NULL OR min_quantity >= 0),
    notes        text NOT NULL DEFAULT '',
    created_by   uuid NOT NULL REFERENCES users (id),
    updated_by   uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

-- One row per product + unit in a household. Checkout relies on this key to
-- merge purchases; 500 g and 0.5 kg stay separate on purpose (ADR 0006).
CREATE UNIQUE INDEX inventory_items_hh_name_unit_key
    ON inventory_items (household_id, lower(btrim(name)), unit);

-- +goose StatementBegin
CREATE TABLE inventory_movements (
    id                 uuid PRIMARY KEY,
    household_id       uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    inventory_item_id  uuid NOT NULL REFERENCES inventory_items (id) ON DELETE CASCADE,
    delta              numeric(12,3) NOT NULL,
    quantity_after     numeric(12,3) NOT NULL CHECK (quantity_after >= 0),
    reason             text NOT NULL CHECK (
        reason IN ('purchase', 'consume', 'adjust', 'discard', 'initial')
    ),
    note               text NOT NULL DEFAULT '',
    created_by         uuid NOT NULL REFERENCES users (id),
    created_at         timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

CREATE INDEX inventory_movements_hh_created_idx
    ON inventory_movements (household_id, created_at DESC);
CREATE INDEX inventory_movements_item_created_idx
    ON inventory_movements (inventory_item_id, created_at DESC);

-- Structured quantity on shopping items. The legacy `quantity text` stays for
-- compatibility but the UI no longer writes it (ADR 0006).
ALTER TABLE shopping_items ADD COLUMN quantity_value numeric(12,3);
ALTER TABLE shopping_items ADD COLUMN unit text;

ALTER TABLE shopping_items
    ADD CONSTRAINT shopping_items_quantity_value_check
    CHECK (quantity_value IS NULL OR quantity_value > 0);
ALTER TABLE shopping_items
    ADD CONSTRAINT shopping_items_unit_check
    CHECK (unit IS NULL OR unit IN ('un', 'kg', 'g', 'l', 'ml', 'pack', 'cx'));
ALTER TABLE shopping_items
    ADD CONSTRAINT shopping_items_quantity_unit_check
    CHECK ((quantity_value IS NULL) = (unit IS NULL));

-- +goose Down
ALTER TABLE shopping_items DROP CONSTRAINT shopping_items_quantity_unit_check;
ALTER TABLE shopping_items DROP CONSTRAINT shopping_items_unit_check;
ALTER TABLE shopping_items DROP CONSTRAINT shopping_items_quantity_value_check;
ALTER TABLE shopping_items DROP COLUMN unit;
ALTER TABLE shopping_items DROP COLUMN quantity_value;

DROP TABLE inventory_movements;
DROP TABLE inventory_items;
