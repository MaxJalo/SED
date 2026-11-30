-- +goose Up
CREATE TABLE IF NOT EXISTS document_directions (
    code text PRIMARY KEY,
    organization_code text NOT NULL DEFAULT 'org-01',
    name text NOT NULL,
    director_name text NOT NULL DEFAULT '',
    director_user_id text NOT NULL DEFAULT '',
    assistant_user_id text NOT NULL DEFAULT '',
    has_approvers boolean NOT NULL DEFAULT true,
    sort_order int NOT NULL DEFAULT 0
);

INSERT INTO document_directions (code, organization_code, name, director_name, director_user_id, assistant_user_id, has_approvers, sort_order) VALUES
    ('амураль', 'org-01', 'Амураль И.Б.', 'Амураль И.Б.', '', '', true, 10),
    ('коммерческий', 'org-01', 'Коммерческий директор', 'Драгун Е.И.', '', '', true, 20),
    ('торговый_дом', 'org-01', 'Директор Торгового дома', 'Яровая Н.К.', '', '', true, 30),
    ('управление_делами', 'org-01', 'Управление делами', 'Игнатьева Е.В.', '', '', true, 40),
    ('директор_нпо', 'org-01', 'Директор НПО / Технический директор', 'Улановский К.В.', '', '', true, 50),
    ('главный_конструктор', 'org-01', 'Главный конструктор', 'Слонько А.Н.', '', '', true, 60),
    ('финансовый', 'org-01', 'Финансовый директор', 'Бондаренко Г.С.', '', '', true, 70),
    ('производство_1', 'org-01', 'Директор производства №1', 'Хаишбашян А.Л.', '', '', true, 80),
    ('производство_2', 'org-01', 'Директор производства №2', 'Цай О.И.', '', '', true, 90),
    ('мгс', 'org-01', 'Директор МГС', 'Махлин К.Р.', '', '', true, 100),
    ('сервис', 'org-01', 'Директор по сервисному обслуживанию', 'Орлов А.Н.', '', '', true, 110),
    ('ип_корниенко', 'org-01', 'ИП Корниенко М.В.', 'Бирюков А.С.', '', '', true, 120),
    ('прочие_внутренние', 'org-01', 'Прочие внутренние', '', '', '', false, 130)
ON CONFLICT (code) DO NOTHING;

CREATE TABLE IF NOT EXISTS document_topics (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_code text NOT NULL DEFAULT 'org-01',
    title text NOT NULL,
    created_by text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_code, title)
);

INSERT INTO document_topics (organization_code, title, created_by) VALUES
    ('org-01', 'Поставка комплектующих', 'system'),
    ('org-01', 'Согласование договора', 'system'),
    ('org-01', 'Оплата счёта', 'system'),
    ('org-01', 'Претензия по качеству', 'system'),
    ('org-01', 'Кадровый вопрос', 'system'),
    ('org-01', 'Закупка оборудования', 'system'),
    ('org-01', 'ИТ-обеспечение', 'system'),
    ('org-01', 'Производственное задание', 'system'),
    ('org-01', 'Гарантийное и сервисное обслуживание', 'system'),
    ('org-01', 'Организационно-распорядительный вопрос', 'system')
ON CONFLICT (organization_code, title) DO NOTHING;

ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS direction_code text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS is_confidential boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS external_number text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS external_date date,
    ADD COLUMN IF NOT EXISTS delivery_channel text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS is_claim boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS topic_text text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS instructed_by_user_id text NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS valid_until date,
    ADD COLUMN IF NOT EXISTS protocol_data jsonb NOT NULL DEFAULT '{}'::jsonb;

CREATE INDEX IF NOT EXISTS documents_direction_idx ON documents (organization_code, direction_code) WHERE direction_code <> '';

INSERT INTO document_subtypes (
    id, type_code, code, name, business_domain, default_title, body_template, default_importance, default_service_name
) VALUES
    (
        gen_random_uuid(),
        'договор',
        'спецификация',
        'Спецификация к договору',
        'продажи',
        'Спецификация к договору поставки',
        'Перечень поставляемой продукции, количество, цена и сроки отгрузки согласно условиям основного договора.',
        'обычная',
        ''
    ),
    (
        gen_random_uuid(),
        'договор',
        'протокол_разногласий',
        'Протокол разногласий',
        'общий',
        'Протокол разногласий к договору',
        'Редакция контрагента и редакция предприятия по спорным условиям договора.',
        'повышенная',
        ''
    )
ON CONFLICT (code) DO NOTHING;

CREATE TABLE IF NOT EXISTS due_extension_requests (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id uuid NOT NULL REFERENCES step_tasks (id) ON DELETE CASCADE,
    document_id uuid NOT NULL REFERENCES documents (id) ON DELETE CASCADE,
    requested_by text NOT NULL,
    author_user_id text NOT NULL,
    old_due_at timestamptz,
    proposed_due_at timestamptz NOT NULL,
    approved_due_at timestamptz,
    reason text NOT NULL,
    response_comment text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'ожидает',
    created_at timestamptz NOT NULL DEFAULT now(),
    decided_at timestamptz
);

CREATE INDEX IF NOT EXISTS due_extension_requests_author_idx ON due_extension_requests (author_user_id, status, created_at DESC);
CREATE INDEX IF NOT EXISTS due_extension_requests_req_idx ON due_extension_requests (requested_by, created_at DESC);
CREATE INDEX IF NOT EXISTS due_extension_requests_task_idx ON due_extension_requests (task_id);

CREATE TABLE IF NOT EXISTS user_task_control_hidden (
    user_id text NOT NULL,
    task_id uuid NOT NULL REFERENCES step_tasks (id) ON DELETE CASCADE,
    hidden_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, task_id)
);

ALTER TABLE user_bookmarks
    ADD COLUMN IF NOT EXISTS remind_at date;

-- +goose Down
ALTER TABLE user_bookmarks
    DROP COLUMN IF EXISTS remind_at;

DROP TABLE IF EXISTS user_task_control_hidden;

DROP INDEX IF EXISTS due_extension_requests_task_idx;
DROP INDEX IF EXISTS due_extension_requests_req_idx;
DROP INDEX IF EXISTS due_extension_requests_author_idx;
DROP TABLE IF EXISTS due_extension_requests;

DELETE FROM document_subtypes WHERE code IN ('спецификация', 'протокол_разногласий');

DROP INDEX IF EXISTS documents_direction_idx;
ALTER TABLE documents
    DROP COLUMN IF EXISTS protocol_data,
    DROP COLUMN IF EXISTS valid_until,
    DROP COLUMN IF EXISTS instructed_by_user_id,
    DROP COLUMN IF EXISTS topic_text,
    DROP COLUMN IF EXISTS is_claim,
    DROP COLUMN IF EXISTS delivery_channel,
    DROP COLUMN IF EXISTS external_date,
    DROP COLUMN IF EXISTS external_number,
    DROP COLUMN IF EXISTS is_confidential,
    DROP COLUMN IF EXISTS direction_code;

DROP TABLE IF EXISTS document_topics;
DROP TABLE IF EXISTS document_directions;
