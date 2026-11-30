-- +goose Up
INSERT INTO document_subtypes (
    id, type_code, code, name, business_domain, default_title, body_template, default_importance, default_service_name
) VALUES (
    '10000001-0000-4000-8000-000000000020',
    'служебная_записка',
    'материальная_стимуляция',
    'Материальная стимуляция',
    'общий',
    'Служебная записка о материальной стимуляции',
    'Назначаю рассмотрение материальной стимуляции по факту просрочки исполнения.' || E'\n' ||
    'Исполнитель указан адресатом. Срок решения руководителя — 3 дня, затем согласование проходит автоматически.' || E'\n' ||
    'Метод: при подтверждённой просрочке премия за период просрочки не начисляется. Если руководитель не согласует меру, просрочка не учитывается.',
    'повышенная',
    ''
) ON CONFLICT (code) DO NOTHING;

ALTER TABLE step_tasks
    ADD COLUMN IF NOT EXISTS overdue_excused boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS due_shift_offers (
    task_id uuid PRIMARY KEY REFERENCES step_tasks (id) ON DELETE CASCADE,
    offered_at timestamptz NOT NULL DEFAULT now(),
    proposed_due_at date NOT NULL
);

CREATE TABLE IF NOT EXISTS material_stimulation_items (
    task_id uuid PRIMARY KEY REFERENCES step_tasks (id) ON DELETE CASCADE,
    document_id uuid NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS material_stimulation_items;
DROP TABLE IF EXISTS due_shift_offers;
ALTER TABLE step_tasks DROP COLUMN IF EXISTS overdue_excused;
DELETE FROM document_subtypes WHERE code = 'материальная_стимуляция';
