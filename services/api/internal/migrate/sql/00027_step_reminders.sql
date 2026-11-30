-- +goose Up
ALTER TABLE route_steps
    ADD COLUMN IF NOT EXISTS remind_on date;

ALTER TABLE control_reminders
    ADD COLUMN IF NOT EXISTS step_id uuid REFERENCES route_steps (id) ON DELETE CASCADE,
    ADD COLUMN IF NOT EXISTS task_id uuid REFERENCES step_tasks (id) ON DELETE CASCADE;

DROP INDEX IF EXISTS control_reminders_open_doc_idx;
CREATE UNIQUE INDEX IF NOT EXISTS control_reminders_open_doc_idx
    ON control_reminders (document_id)
    WHERE state = 'назначена' AND task_id IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS control_reminders_open_task_idx
    ON control_reminders (task_id)
    WHERE state = 'назначена' AND task_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS control_reminders_open_task_idx;
DROP INDEX IF EXISTS control_reminders_open_doc_idx;
CREATE UNIQUE INDEX IF NOT EXISTS control_reminders_open_doc_idx
    ON control_reminders (document_id)
    WHERE state = 'назначена';
ALTER TABLE control_reminders DROP COLUMN IF EXISTS task_id;
ALTER TABLE control_reminders DROP COLUMN IF EXISTS step_id;
ALTER TABLE route_steps DROP COLUMN IF EXISTS remind_on;
