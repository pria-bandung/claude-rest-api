-- +goose Up
CREATE TABLE users (
    id                  INTEGER PRIMARY KEY AUTOINCREMENT,
    username            TEXT    NOT NULL,
    description         TEXT    NOT NULL DEFAULT '',
    avatar_url          TEXT    NOT NULL DEFAULT '',
    created_at          TEXT    NOT NULL,
    updated_at          TEXT    NOT NULL,
    username_changed_at TEXT    NOT NULL,
    deleted_at          TEXT
);

-- Username is unique only among active (non-deleted) users, so a soft-deleted
-- username can be reused.
CREATE UNIQUE INDEX ux_users_username_active
    ON users (username)
    WHERE deleted_at IS NULL;

-- +goose Down
DROP INDEX ux_users_username_active;
DROP TABLE users;
