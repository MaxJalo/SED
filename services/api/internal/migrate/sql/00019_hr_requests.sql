-- +goose Up
ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS period_start date,
    ADD COLUMN IF NOT EXISTS period_end date;

INSERT INTO document_types (id, code, name, stream_kind) VALUES
    ('b0000001-0000-4000-8000-000000000130', 'заявление_отпуск', 'Заявление на отпуск', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000131', 'заявление_отгул_выходной', 'Заявление на отгул за работу в выходной', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000132', 'заявление_отгул_без_сохранения', 'Заявление на отпуск без сохранения зарплаты', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000133', 'заявление_увольнение', 'Заявление на увольнение', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000134', 'заявление_иное', 'Иное кадровое заявление', 'внутренний'),
    ('b0000001-0000-4000-8000-000000000135', 'приказ_отгул_выходной', 'Приказ о дне отдыха за работу в выходной', 'личный_состав'),
    ('b0000001-0000-4000-8000-000000000136', 'приказ_отгул_без_сохранения', 'Приказ об отпуске без сохранения зарплаты', 'личный_состав')
ON CONFLICT (code) DO NOTHING;

INSERT INTO routes (id, type_id, is_template, status) VALUES
    ('a0000001-0000-4000-8000-000000000130', 'b0000001-0000-4000-8000-000000000130', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000131', 'b0000001-0000-4000-8000-000000000131', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000132', 'b0000001-0000-4000-8000-000000000132', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000133', 'b0000001-0000-4000-8000-000000000133', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000134', 'b0000001-0000-4000-8000-000000000134', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000135', 'b0000001-0000-4000-8000-000000000135', true, 'действует'),
    ('a0000001-0000-4000-8000-000000000136', 'b0000001-0000-4000-8000-000000000136', true, 'действует')
ON CONFLICT (id) DO NOTHING;

INSERT INTO route_steps (
    id, route_id, order_no, parallel_group, kind, caption, is_blocking, is_mandatory, is_order_locked, sla_enabled, due_days, condition_rule, assignee_role
) VALUES
    -- Заявления: руководитель подразделения (или директор) -> руководитель кадров
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000130', 1, NULL, 'approval', 'Согласование руководителя', true, true, true, true, 2, '', 'request_approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000130', 2, NULL, 'execution', 'Оформление приказа в кадрах', true, true, true, true, 3, '', 'hr_head'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000131', 1, NULL, 'approval', 'Согласование руководителя', true, true, true, true, 2, '', 'request_approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000131', 2, NULL, 'execution', 'Оформление приказа в кадрах', true, true, true, true, 3, '', 'hr_head'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000132', 1, NULL, 'approval', 'Согласование руководителя', true, true, true, true, 2, '', 'request_approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000132', 2, NULL, 'execution', 'Оформление приказа в кадрах', true, true, true, true, 3, '', 'hr_head'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000133', 1, NULL, 'approval', 'Согласование руководителя', true, true, true, true, 2, '', 'request_approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000133', 2, NULL, 'execution', 'Оформление приказа в кадрах', true, true, true, true, 3, '', 'hr_head'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000134', 1, NULL, 'approval', 'Согласование руководителя', true, true, true, true, 2, '', 'request_approver'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000134', 2, NULL, 'execution', 'Оформление в кадрах', true, true, true, true, 3, '', 'hr_head'),
    -- Приказы по отгулам: подпись директора -> ознакомление сотрудника
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000135', 1, NULL, 'signing', 'Подпись руководителя предприятия', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000135', 2, NULL, 'acknowledgment', 'Ознакомление сотрудника', true, true, false, true, 3, '', 'addressee'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000136', 1, NULL, 'signing', 'Подпись руководителя предприятия', true, true, true, true, 2, '', 'signer'),
    (gen_random_uuid(), 'a0000001-0000-4000-8000-000000000136', 2, NULL, 'acknowledgment', 'Ознакомление сотрудника', true, true, false, true, 3, '', 'addressee');

-- +goose Down
DELETE FROM route_steps
WHERE route_id IN (
    SELECT id FROM routes WHERE id::text LIKE 'a0000001-0000-4000-8000-00000000013%'
);
DELETE FROM routes WHERE id::text LIKE 'a0000001-0000-4000-8000-00000000013%';
DELETE FROM document_types WHERE id::text LIKE 'b0000001-0000-4000-8000-00000000013%';

ALTER TABLE documents
    DROP COLUMN IF EXISTS period_end,
    DROP COLUMN IF EXISTS period_start;
