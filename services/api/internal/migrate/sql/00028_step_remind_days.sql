-- +goose Up
ALTER TABLE route_steps
    ADD COLUMN IF NOT EXISTS remind_days integer;

ALTER TABLE step_tasks
    ADD COLUMN IF NOT EXISTS remind_at timestamptz;

-- +goose Down
ALTER TABLE step_tasks DROP COLUMN IF EXISTS remind_at;
ALTER TABLE route_steps DROP COLUMN IF EXISTS remind_days;
