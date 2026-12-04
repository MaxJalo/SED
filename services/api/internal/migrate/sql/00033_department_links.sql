-- +goose Up
CREATE TABLE IF NOT EXISTS department_links (
    organization_code text NOT NULL,
    department_code text NOT NULL,
    parent_code text NOT NULL,
    updated_by text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_code, department_code)
);

-- +goose Down
DROP TABLE IF EXISTS department_links;
