-- +goose Up
ALTER TABLE routes
    ADD COLUMN IF NOT EXISTS created_by text NOT NULL DEFAULT '';

ALTER TABLE route_steps
    ADD COLUMN IF NOT EXISTS is_standard_locked boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE route_steps DROP COLUMN IF EXISTS is_standard_locked;
ALTER TABLE routes DROP COLUMN IF EXISTS created_by;
