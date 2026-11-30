-- +goose Up
-- Страница реестра для сотрудника, который читает неконфиденциальные карточки организации целиком.
-- Полный индекс (organization_code, created_at DESC, id DESC) уже есть: documents_org_created_idx.
CREATE INDEX IF NOT EXISTS documents_registry_page_idx
    ON documents (organization_code, created_at DESC, id DESC)
    WHERE is_confidential = false;

CREATE INDEX IF NOT EXISTS documents_confidential_page_idx
    ON documents (organization_code, created_at DESC, id DESC)
    WHERE is_confidential = true;

-- Сводка задач: отбор по исполнителю и документу.
CREATE INDEX IF NOT EXISTS step_tasks_assignee_document_idx
    ON step_tasks (assignee_user_id, document_id);

-- Фильтр «предыдущий блокирующий шаг не закрыт»: шаг маршрута и состояние задачи шага.
CREATE INDEX IF NOT EXISTS route_steps_blocking_order_idx
    ON route_steps (route_id, order_no)
    WHERE is_blocking;

CREATE INDEX IF NOT EXISTS step_tasks_step_state_idx
    ON step_tasks (step_id, state);

-- +goose Down
DROP INDEX IF EXISTS step_tasks_step_state_idx;
DROP INDEX IF EXISTS route_steps_blocking_order_idx;
DROP INDEX IF EXISTS step_tasks_assignee_document_idx;
DROP INDEX IF EXISTS documents_confidential_page_idx;
DROP INDEX IF EXISTS documents_registry_page_idx;
