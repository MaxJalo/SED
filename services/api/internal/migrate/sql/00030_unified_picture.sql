-- +goose Up
-- Проектный контур и финансовый маршрут. Часы файла переведены в рабочие дни:
-- 8 часов = 1 день, округление вверх, меньше дня остаётся одним днём, пустые часы = 3 дня.
-- Создание документа шагом маршрута не считается. Строк, которых нет в файле, здесь нет.

INSERT INTO document_types (id, code, name, stream_kind) VALUES
    ('b0000001-0000-4000-8000-000000000016', 'график_запуска', 'График запуска проектов', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000017', 'распоряжение_о_начале', 'Распоряжение о начале проекта', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000018', 'приказ_о_начале', 'Приказ о начале проекта', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000019', 'приказ_об_изменении', 'Приказ об изменении проекта', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000020', 'акт_проекта', 'Акт выполненных работ по проекту', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000021', 'бддс', 'Бюджет движения денежных средств', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000022', 'заключение_фс', 'Заключение финансовой службы', 'внутренний')
ON CONFLICT (id) DO NOTHING;

INSERT INTO routes (id, type_id, is_template, status) VALUES
    ('a0000001-0000-4000-8000-000000000016', 'b0000001-0000-4000-8000-000000000016', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000017', 'b0000001-0000-4000-8000-000000000017', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000018', 'b0000001-0000-4000-8000-000000000018', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000019', 'b0000001-0000-4000-8000-000000000019', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000020', 'b0000001-0000-4000-8000-000000000020', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000021', 'b0000001-0000-4000-8000-000000000021', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000022', 'b0000001-0000-4000-8000-000000000022', true, 'действует')
ON CONFLICT (id) DO NOTHING;

INSERT INTO route_steps (
    id, route_id, order_no, parallel_group, kind, caption, is_blocking, is_mandatory, is_order_locked, is_standard_locked,
    sla_enabled, due_days, condition_rule, assignee_role
) VALUES
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000016', 1, NULL, 'review', 'Проверка РПО', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000016', 2, 2, 'approval', 'Согласование заинтересованными', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000016', 2, 2, 'approval', 'Согласование инвестора', true, true, true, true, true, 1, 'has_funding', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000016', 3, NULL, 'signing', 'Утверждение', true, true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000016', 4, NULL, 'acknowledgment', 'Ознакомление', false, true, true, true, true, 1, '', 'observer'),

    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000017', 1, NULL, 'approval', 'Согласование куратора', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000017', 2, NULL, 'review', 'Согласование РПО', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000017', 3, NULL, 'approval', 'Согласование заказчика', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000017', 4, NULL, 'approval', 'Согласование инвестора', true, true, true, true, true, 1, 'has_funding', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000017', 5, NULL, 'signing', 'Утверждение', true, true, true, true, true, 1, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000017', 6, NULL, 'execution', 'Назначение совещания', true, true, true, true, true, 1, '', 'executor'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000017', 7, NULL, 'execution', 'Задача руководителю проекта', true, true, true, true, true, 3, '', 'executor'),

    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000018', 1, NULL, 'review', 'Проверка комплекта РПО', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000018', 2, NULL, 'approval', 'Согласование куратора', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000018', 3, NULL, 'approval', 'Согласование заказчика', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000018', 4, NULL, 'approval', 'Согласование инвестора', true, true, true, true, true, 1, 'has_funding', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000018', 5, NULL, 'approval', 'Согласование портфельных ролей', true, true, true, true, true, 1, 'in_portfolio', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000018', 6, NULL, 'signing', 'Утверждение', true, true, true, true, true, 1, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000018', 7, NULL, 'registration', 'Регистрация', true, true, true, true, true, 1, '', 'clerk'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000018', 8, NULL, 'execution', 'Задача руководителю проекта', true, true, true, true, true, 3, '', 'executor'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000018', 9, NULL, 'acknowledgment', 'Ознакомление рабочей группы', false, true, true, true, true, 1, '', 'observer'),

    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000019', 1, NULL, 'review', 'Анализ причин', true, true, true, true, true, 3, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000019', 2, NULL, 'approval', 'Передача на комитет', true, true, true, true, true, 3, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000019', 3, NULL, 'review', 'Проверка РПО', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000019', 4, NULL, 'approval', 'Согласование финансов', true, true, true, true, true, 3, 'budget_changed', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000019', 5, NULL, 'approval', 'Согласование проектных ролей', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000019', 6, NULL, 'signing', 'Утверждение', true, true, true, true, true, 3, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000019', 7, NULL, 'registration', 'Регистрация', true, true, true, true, true, 3, '', 'clerk'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000019', 8, NULL, 'execution', 'Обновление базового плана', true, true, true, true, true, 1, '', 'executor'),

    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000020', 1, NULL, 'approval', 'Качество', true, true, true, true, true, 1, 'act_quality', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000020', 2, NULL, 'approval', 'Производство', true, true, true, true, true, 1, 'act_production', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000020', 3, NULL, 'approval', 'Продажи', true, true, true, true, true, 1, 'act_sales', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000020', 4, NULL, 'review', 'Проверка РПО', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000020', 5, NULL, 'review', 'Отметка архива', true, true, true, true, true, 1, '', 'clerk'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000020', 6, NULL, 'approval', 'Согласование финансов', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000020', 7, NULL, 'approval', 'Согласование куратора', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000020', 8, NULL, 'approval', 'Согласование заказчика', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000020', 9, NULL, 'approval', 'Согласование инвестора', true, true, true, true, true, 1, 'has_funding', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000020', 10, NULL, 'approval', 'Согласование ПСД', true, true, true, true, true, 1, 'act_psd', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000020', 11, NULL, 'signing', 'Закрытие проекта', true, true, true, true, true, 1, '', 'signer'),

    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000021', 1, NULL, 'execution', 'Передача затрат', true, true, true, true, true, 1, '', 'executor'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000021', 2, NULL, 'execution', 'Формирование ДДС', true, true, true, true, true, 1, '', 'executor'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000021', 3, NULL, 'approval', 'Согласование резерва', true, true, true, true, true, 1, 'has_reserve', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000021', 4, NULL, 'signing', 'Утверждение инвестором', true, true, true, true, true, 1, 'has_funding', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000021', 5, NULL, 'approval', 'Согласование главного бухгалтера', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000021', 6, NULL, 'acknowledgment', 'Передача руководителю проекта', false, true, true, true, true, 1, '', 'observer'),

    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000022', 1, NULL, 'execution', 'Расчёт ОЦОиЭП', true, true, true, true, true, 1, '', 'executor'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000022', 2, NULL, 'approval', 'Виза начальника ОЦОиЭП', true, true, true, true, true, 1, '', 'approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000022', 3, NULL, 'signing', 'Утверждение финансового директора', true, true, true, true, true, 1, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000022', 4, NULL, 'approval', 'Согласование куратора, заказчика и инвестора', true, true, true, true, true, 1, '', 'approver');

INSERT INTO document_subtypes (
    id, type_code, code, name, business_domain, default_title, body_template, default_importance, default_service_name
) VALUES (
    '10000001-0000-4000-8000-000000000030',
    'приказ',
    'премирование',
    'Премирование',
    'общий',
    'Приказ о премировании',
    'Состав премии, период и сумма. Расчёт зарплаты остаётся в 1С.',
    'обычная',
    ''
) ON CONFLICT (code) DO NOTHING;

UPDATE document_subtypes
SET type_code = 'допсоглашение',
    name = 'Протокол разногласий',
    default_title = 'Протокол разногласий к дополнительному соглашению'
WHERE code = 'протокол_разногласий';

CREATE TABLE IF NOT EXISTS project_cards (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_code text NOT NULL,
    title text NOT NULL,
    is_miniproject boolean NOT NULL DEFAULT false,
    created_by text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS project_cards_org_idx ON project_cards (organization_code, created_at DESC);

CREATE TABLE IF NOT EXISTS project_resources (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    card_id uuid NOT NULL REFERENCES project_cards (id) ON DELETE CASCADE,
    person_name text NOT NULL,
    hours numeric NOT NULL DEFAULT 0,
    money numeric NOT NULL DEFAULT 0
);

-- +goose Down
DROP TABLE IF EXISTS project_resources;
DROP TABLE IF EXISTS project_cards;

UPDATE document_subtypes
SET type_code = 'договор',
    name = 'Протокол разногласий',
    default_title = 'Протокол разногласий к договору'
WHERE code = 'протокол_разногласий';

DELETE FROM document_subtypes WHERE code = 'премирование';

DELETE FROM route_steps WHERE route_id IN (
    'a0000001-0000-4000-8000-000000000016',
    'a0000001-0000-4000-8000-000000000017',
    'a0000001-0000-4000-8000-000000000018',
    'a0000001-0000-4000-8000-000000000019',
    'a0000001-0000-4000-8000-000000000020',
    'a0000001-0000-4000-8000-000000000021',
    'a0000001-0000-4000-8000-000000000022'
);
DELETE FROM routes WHERE id IN (
    'a0000001-0000-4000-8000-000000000016',
    'a0000001-0000-4000-8000-000000000017',
    'a0000001-0000-4000-8000-000000000018',
    'a0000001-0000-4000-8000-000000000019',
    'a0000001-0000-4000-8000-000000000020',
    'a0000001-0000-4000-8000-000000000021',
    'a0000001-0000-4000-8000-000000000022'
);
DELETE FROM document_types WHERE code IN (
    'график_запуска', 'распоряжение_о_начале', 'приказ_о_начале', 'приказ_об_изменении',
    'акт_проекта', 'бддс', 'заключение_фс'
);
