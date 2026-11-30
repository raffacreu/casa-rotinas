-- +goose Up
-- +goose StatementBegin
CREATE TABLE households (
    id         uuid PRIMARY KEY,
    name       text NOT NULL CHECK (length(trim(name)) > 0),
    timezone   text NOT NULL DEFAULT 'America/Sao_Paulo',
    created_at timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE users (
    id            uuid PRIMARY KEY,
    email         text NOT NULL,
    password_hash text NOT NULL,
    display_name  text NOT NULL CHECK (length(trim(display_name)) > 0),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

CREATE UNIQUE INDEX users_email_lower_key ON users (lower(email));

-- +goose StatementBegin
CREATE TABLE household_members (
    household_id uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role         text NOT NULL CHECK (role IN ('owner', 'member')),
    joined_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (household_id, user_id)
);
-- +goose StatementEnd

-- One household per user in the MVP. Relax when multi-household memberships ship.
CREATE UNIQUE INDEX household_members_one_household_per_user ON household_members (user_id);

-- +goose StatementBegin
CREATE TABLE invitations (
    id           uuid PRIMARY KEY,
    household_id uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    email        text NOT NULL,
    token_hash   text NOT NULL UNIQUE,
    invited_by   uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at   timestamptz NOT NULL,
    accepted_at  timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

CREATE INDEX invitations_household_created_idx
    ON invitations (household_id, created_at DESC);

-- +goose StatementBegin
CREATE TABLE sessions (
    id           uuid PRIMARY KEY,
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash   text NOT NULL UNIQUE,
    user_agent   text NOT NULL DEFAULT '',
    expires_at   timestamptz NOT NULL,
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    created_at   timestamptz NOT NULL DEFAULT now()
);
-- +goose StatementEnd

CREATE INDEX sessions_user_idx ON sessions (user_id);
CREATE INDEX sessions_expires_idx ON sessions (expires_at);

-- +goose Down
DROP TABLE sessions;
DROP TABLE invitations;
DROP TABLE household_members;
DROP TABLE users;
DROP TABLE households;