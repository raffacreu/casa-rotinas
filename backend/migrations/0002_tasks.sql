-- +goose Up
-- +goose StatementBegin
CREATE TABLE subjects (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (length(trim(name)) > 0),
    kind         text NOT NULL CHECK (kind IN ('person', 'pet', 'appliance', 'other')),
    notes        text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

CREATE INDEX subjects_household_name_idx ON subjects (household_id, name);

-- +goose StatementBegin
CREATE TABLE tasks (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    title        text NOT NULL CHECK (length(trim(title)) > 0),
    notes        text NOT NULL DEFAULT '',
    category     text NOT NULL CHECK (category IN ('chore', 'maintenance', 'health', 'other')),
    assignee_id  uuid REFERENCES users (id) ON DELETE SET NULL,
    subject_id   uuid REFERENCES subjects (id) ON DELETE SET NULL,
    rrule        text,
    dtstart      date NOT NULL,
    due_time     time,
    active       boolean NOT NULL DEFAULT true,
    created_by   uuid NOT NULL REFERENCES users (id),
    created_at   timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

CREATE INDEX tasks_hh_active_category_idx ON tasks (household_id, active, category);

-- +goose StatementBegin
CREATE TABLE task_occurrences (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    task_id      uuid NOT NULL REFERENCES tasks (id) ON DELETE CASCADE,
    due_on       date NOT NULL,
    status       text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'done', 'skipped')),
    completed_by uuid REFERENCES users (id) ON DELETE SET NULL,
    completed_at timestamptz,
    note         text NOT NULL DEFAULT '',
    created_at   timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

CREATE INDEX task_occurrences_hh_due_status_idx
    ON task_occurrences (household_id, due_on, status);
CREATE UNIQUE INDEX task_occurrences_task_due_key
    ON task_occurrences (task_id, due_on);

-- +goose Down
DROP TABLE task_occurrences;
DROP TABLE tasks;
DROP TABLE subjects;
