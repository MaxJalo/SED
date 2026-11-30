-- +goose Up
ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS control_due_date date;

ALTER TABLE due_extension_requests
    ADD COLUMN IF NOT EXISTS approver_user_id text NOT NULL DEFAULT '';

UPDATE due_extension_requests
SET approver_user_id = author_user_id
WHERE approver_user_id = '';

CREATE TABLE IF NOT EXISTS control_reminders (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    document_id uuid NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
    assignee_user_id text NOT NULL,
    state text NOT NULL DEFAULT 'назначена',
    opened_at timestamptz NOT NULL DEFAULT now(),
    closed_at timestamptz
);

CREATE UNIQUE INDEX IF NOT EXISTS control_reminders_open_doc_idx
    ON control_reminders (document_id)
    WHERE state = 'назначена';

CREATE INDEX IF NOT EXISTS control_reminders_assignee_idx
    ON control_reminders (assignee_user_id, state, opened_at DESC);

-- +goose Down
DROP INDEX IF EXISTS control_reminders_assignee_idx;
DROP INDEX IF EXISTS control_reminders_open_doc_idx;
DROP TABLE IF EXISTS control_reminders;
ALTER TABLE due_extension_requests DROP COLUMN IF EXISTS approver_user_id;
ALTER TABLE documents DROP COLUMN IF EXISTS control_due_date;
