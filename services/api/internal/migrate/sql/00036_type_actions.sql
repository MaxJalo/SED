-- +goose Up
ALTER TABLE document_types
    ADD COLUMN IF NOT EXISTS actions jsonb NOT NULL DEFAULT '[]'::jsonb;

-- +goose Down
ALTER TABLE document_types
    DROP COLUMN IF EXISTS actions;
