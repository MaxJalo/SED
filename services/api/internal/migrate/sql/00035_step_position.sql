-- +goose Up
ALTER TABLE route_steps
    ADD COLUMN IF NOT EXISTS assignee_position text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE route_steps
    DROP COLUMN IF EXISTS assignee_position;
