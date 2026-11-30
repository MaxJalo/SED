-- +goose Up
CREATE TABLE IF NOT EXISTS hr_people (
    id uuid PRIMARY KEY,
    organization_code text NOT NULL,
    full_name text NOT NULL,
    position text NOT NULL,
    department_code text NOT NULL,
    department_name text NOT NULL,
    manager_user_id text NOT NULL,
    roles text[] NOT NULL DEFAULT ARRAY['author', 'executor'],
    document_id uuid,
    created_by text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS hr_people_org_idx ON hr_people (organization_code, created_at);

-- +goose Down
DROP TABLE IF EXISTS hr_people;
