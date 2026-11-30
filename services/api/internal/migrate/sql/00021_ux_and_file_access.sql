-- +goose Up
ALTER TABLE organization_profiles
    ADD COLUMN IF NOT EXISTS incoming_registrar_user_id text NOT NULL DEFAULT '';

ALTER TABLE route_steps
    ADD COLUMN IF NOT EXISTS added_by_user boolean NOT NULL DEFAULT false;

ALTER TABLE files
    ADD COLUMN IF NOT EXISTS uploaded_by text NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS file_access (
    file_id uuid NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    user_id text NOT NULL,
    granted_by text NOT NULL DEFAULT '',
    granted_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (file_id, user_id)
);

CREATE INDEX IF NOT EXISTS file_access_user_idx ON file_access (user_id);

-- +goose Down
DROP INDEX IF EXISTS file_access_user_idx;
DROP TABLE IF EXISTS file_access;
ALTER TABLE files DROP COLUMN IF EXISTS uploaded_by;
ALTER TABLE route_steps DROP COLUMN IF EXISTS added_by_user;
ALTER TABLE organization_profiles DROP COLUMN IF EXISTS incoming_registrar_user_id;
