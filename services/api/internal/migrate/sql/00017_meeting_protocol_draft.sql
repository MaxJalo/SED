-- +goose Up
ALTER TABLE calendar_events
    ADD COLUMN IF NOT EXISTS repeat_rule text NOT NULL DEFAULT 'none' CHECK (repeat_rule IN ('none', 'daily', 'weekly', 'monthly')),
    ADD COLUMN IF NOT EXISTS protocol_draft jsonb NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS watch_user_ids jsonb NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS parent_meeting_id uuid REFERENCES calendar_events(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS protocol_due_processed boolean NOT NULL DEFAULT false;

CREATE INDEX IF NOT EXISTS calendar_events_due_idx
    ON calendar_events (ends_at)
    WHERE kind = 'meeting' AND protocol_due_processed = false;

-- +goose Down
DROP INDEX IF EXISTS calendar_events_due_idx;
ALTER TABLE calendar_events
    DROP COLUMN IF EXISTS protocol_due_processed,
    DROP COLUMN IF EXISTS parent_meeting_id,
    DROP COLUMN IF EXISTS watch_user_ids,
    DROP COLUMN IF EXISTS protocol_draft,
    DROP COLUMN IF EXISTS repeat_rule;
