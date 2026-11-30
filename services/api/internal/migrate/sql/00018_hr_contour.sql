-- +goose Up
ALTER TABLE contour_grants
    DROP CONSTRAINT IF EXISTS contour_grants_business_domain_check;

ALTER TABLE contour_grants
    ADD CONSTRAINT contour_grants_business_domain_check
    CHECK (business_domain IN ('общий', 'продажи', 'закупки', 'производство', 'кб', 'качество', 'кадры'));

ALTER TABLE contour_grants
    ADD COLUMN IF NOT EXISTS type_codes text[] NOT NULL DEFAULT '{}';

CREATE TABLE IF NOT EXISTS organization_profiles (
    organization_code text PRIMARY KEY,
    full_name text NOT NULL DEFAULT '',
    short_name text NOT NULL DEFAULT '',
    inn text NOT NULL DEFAULT '',
    kpp text NOT NULL DEFAULT '',
    ogrn text NOT NULL DEFAULT '',
    legal_address text NOT NULL DEFAULT '',
    actual_address text NOT NULL DEFAULT '',
    phone text NOT NULL DEFAULT '',
    email text NOT NULL DEFAULT '',
    bank_name text NOT NULL DEFAULT '',
    bik text NOT NULL DEFAULT '',
    settlement_account text NOT NULL DEFAULT '',
    corr_account text NOT NULL DEFAULT '',
    director_position text NOT NULL DEFAULT '',
    director_name text NOT NULL DEFAULT '',
    director_user_id text NOT NULL DEFAULT '',
    authority_basis text NOT NULL DEFAULT '',
    updated_by text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS org_snapshot jsonb,
    ADD COLUMN IF NOT EXISTS target_departments text[] NOT NULL DEFAULT '{}';

INSERT INTO document_types (id, code, name, stream_kind) VALUES
    ('b0000001-0000-4000-8000-000000000101', 'приказ_прием', 'Приказ о приёме на работу', 'личный_состав'),
    ('b0000001-0000-4000-8000-000000000102', 'приказ_перевод', 'Приказ о переводе', 'личный_состав'),
    ('b0000001-0000-4000-8000-000000000103', 'приказ_отпуск', 'Приказ об отпуске', 'личный_состав'),
    ('b0000001-0000-4000-8000-000000000104', 'приказ_командировка', 'Приказ о командировке', 'личный_состав'),
    ('b0000001-0000-4000-8000-000000000105', 'приказ_увольнение', 'Приказ об увольнении', 'личный_состав'),
    ('b0000001-0000-4000-8000-000000000106', 'приказ_поощрение', 'Приказ о поощрении', 'личный_состав'),
    ('b0000001-0000-4000-8000-000000000107', 'приказ_взыскание', 'Приказ о взыскании', 'личный_состав'),
    ('b0000001-0000-4000-8000-000000000108', 'трудовой_договор', 'Трудовой договор', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000109', 'кадровое_допсоглашение', 'Дополнительное соглашение к трудовому договору', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000110', 'стд_р', 'Сведения о трудовой деятельности (СТД-Р)', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000111', 'воинский_учет', 'Карточка воинского учёта и сведения в военкомат', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000112', 'расчетный_листок', 'Расчётный листок', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000113', 'согласие_пдн', 'Согласие на обработку персональных данных', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000114', 'личное_дело', 'Личное дело сотрудника', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000115', 'пвтр', 'Правила внутреннего трудового распорядка (ПВТР)', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000116', 'положение_пдн', 'Положение о персональных данных', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000117', 'положение_оплата', 'Положение об оплате труда и премировании', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000118', 'штатное_расписание', 'Штатное расписание', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000119', 'график_отпусков', 'График отпусков', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000120', 'коллективный_договор', 'Коллективный договор', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000121', 'табель', 'Табель учёта рабочего времени', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000122', 'график_сменности', 'График сменности', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000123', 'книга_трудовых_книжек', 'Книга учёта движения трудовых книжек', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000124', 'журнал_трудовых_договоров', 'Журнал учёта трудовых договоров', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000125', 'инструкция_от', 'Инструкция по охране труда', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000126', 'соут', 'Отчёт и документы СОУТ', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000127', 'журнал_инструктажей', 'Журнал инструктажей по охране труда', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000128', 'медосмотр', 'Направление и заключение медосмотра', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000129', 'несчастный_случай', 'Акт о несчастном случае на производстве', 'внутренний')
ON CONFLICT (code) DO NOTHING;

INSERT INTO routes (id, type_id, is_template, status) VALUES
    ('a0000001-0000-4000-8000-000000000101', 'b0000001-0000-4000-8000-000000000101', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000102', 'b0000001-0000-4000-8000-000000000102', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000103', 'b0000001-0000-4000-8000-000000000103', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000104', 'b0000001-0000-4000-8000-000000000104', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000105', 'b0000001-0000-4000-8000-000000000105', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000106', 'b0000001-0000-4000-8000-000000000106', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000107', 'b0000001-0000-4000-8000-000000000107', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000108', 'b0000001-0000-4000-8000-000000000108', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000109', 'b0000001-0000-4000-8000-000000000109', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000110', 'b0000001-0000-4000-8000-000000000110', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000111', 'b0000001-0000-4000-8000-000000000111', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000112', 'b0000001-0000-4000-8000-000000000112', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000113', 'b0000001-0000-4000-8000-000000000113', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000114', 'b0000001-0000-4000-8000-000000000114', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000115', 'b0000001-0000-4000-8000-000000000115', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000116', 'b0000001-0000-4000-8000-000000000116', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000117', 'b0000001-0000-4000-8000-000000000117', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000118', 'b0000001-0000-4000-8000-000000000118', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000119', 'b0000001-0000-4000-8000-000000000119', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000120', 'b0000001-0000-4000-8000-000000000120', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000121', 'b0000001-0000-4000-8000-000000000121', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000122', 'b0000001-0000-4000-8000-000000000122', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000123', 'b0000001-0000-4000-8000-000000000123', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000124', 'b0000001-0000-4000-8000-000000000124', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000125', 'b0000001-0000-4000-8000-000000000125', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000126', 'b0000001-0000-4000-8000-000000000126', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000127', 'b0000001-0000-4000-8000-000000000127', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000128', 'b0000001-0000-4000-8000-000000000128', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000129', 'b0000001-0000-4000-8000-000000000129', true, 'действует')
ON CONFLICT (id) DO NOTHING;

INSERT INTO route_steps (
    id, route_id, order_no, parallel_group, kind, is_blocking, is_mandatory, is_order_locked, sla_enabled, due_days, condition_rule, assignee_role
) VALUES
    -- Приказы по личному составу, договоры, СТД-Р, воинский учёт, персональные ОТ: подпись директора -> ознакомление сотрудника
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000101', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000101', 2, NULL, 'acknowledgment', true, true, false, true, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000102', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000102', 2, NULL, 'acknowledgment', true, true, false, true, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000103', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000103', 2, NULL, 'acknowledgment', true, true, false, true, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000104', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000104', 2, NULL, 'acknowledgment', true, true, false, true, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000105', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000105', 2, NULL, 'acknowledgment', true, true, false, true, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000106', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000106', 2, NULL, 'acknowledgment', true, true, false, true, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000107', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000107', 2, NULL, 'acknowledgment', true, true, false, true, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000108', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000108', 2, NULL, 'acknowledgment', true, true, false, true, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000109', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000109', 2, NULL, 'acknowledgment', true, true, false, true, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000110', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000110', 2, NULL, 'acknowledgment', true, true, false, true, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000111', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000111', 2, NULL, 'acknowledgment', true, true, false, true, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000128', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000128', 2, NULL, 'acknowledgment', true, true, false, true, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000129', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000129', 2, NULL, 'acknowledgment', true, true, false, true, 3, '', 'addressee'),
    -- Лёгкие без директора: ознакомление сотрудника
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000112', 1, NULL, 'acknowledgment', true, true, false, false, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000113', 1, NULL, 'acknowledgment', true, true, false, false, 3, '', 'addressee'),
    -- Общие акты: подпись директора -> ознакомление по отделам
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000115', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000115', 2, NULL, 'acknowledgment', false, false, false, false, 5, '', 'department_ack'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000116', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000116', 2, NULL, 'acknowledgment', false, false, false, false, 5, '', 'department_ack'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000117', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000117', 2, NULL, 'acknowledgment', false, false, false, false, 5, '', 'department_ack'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000118', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000118', 2, NULL, 'acknowledgment', false, false, false, false, 5, '', 'department_ack'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000119', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000119', 2, NULL, 'acknowledgment', false, false, false, false, 5, '', 'department_ack'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000120', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000120', 2, NULL, 'acknowledgment', false, false, false, false, 5, '', 'department_ack'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000125', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000125', 2, NULL, 'acknowledgment', false, false, false, false, 5, '', 'department_ack'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000126', 1, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000126', 2, NULL, 'acknowledgment', false, false, false, false, 5, '', 'department_ack'),
    -- Табель: руководитель подразделения -> подпись директора
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000121', 1, NULL, 'approval', true, true, false, true, 2, '', 'department_head'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000121', 2, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    -- График сменности: руководитель подразделения -> подпись директора -> ознакомление отдела
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000122', 1, NULL, 'approval', true, true, false, true, 2, '', 'department_head'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000122', 2, NULL, 'signing', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000122', 3, NULL, 'acknowledgment', false, false, false, false, 3, '', 'department_ack');

-- +goose Down
DELETE FROM route_steps
WHERE route_id IN (
    SELECT id FROM routes WHERE id::text LIKE 'a0000001-0000-4000-8000-0000000001%'
);
DELETE FROM routes WHERE id::text LIKE 'a0000001-0000-4000-8000-0000000001%';
DELETE FROM document_types WHERE id::text LIKE 'b0000001-0000-4000-8000-0000000001%';

ALTER TABLE documents
    DROP COLUMN IF EXISTS target_departments,
    DROP COLUMN IF EXISTS org_snapshot;

DROP TABLE IF EXISTS organization_profiles;

ALTER TABLE contour_grants
    DROP COLUMN IF EXISTS type_codes;

ALTER TABLE contour_grants
    DROP CONSTRAINT IF EXISTS contour_grants_business_domain_check;

ALTER TABLE contour_grants
    ADD CONSTRAINT contour_grants_business_domain_check
    CHECK (business_domain IN ('общий', 'продажи', 'закупки', 'производство', 'кб', 'качество'));
