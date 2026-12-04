-- +goose Up
ALTER TABLE route_steps
    ADD COLUMN IF NOT EXISTS is_affirmation boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS spawns jsonb NOT NULL DEFAULT '[]'::jsonb;

-- +goose Down
ALTER TABLE route_steps
    DROP COLUMN IF EXISTS spawns,
    DROP COLUMN IF EXISTS is_affirmation;
