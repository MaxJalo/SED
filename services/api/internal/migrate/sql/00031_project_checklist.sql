-- +goose Up
-- Пункты чек-листа одинаковы для всех проектов. Отметки «исполнено» хранятся на карточке.

CREATE TABLE IF NOT EXISTS project_checklist_items (
    code text PRIMARY KEY,
    phase text NOT NULL CHECK (phase IN ('start', 'finish')),
    position int NOT NULL,
    title text NOT NULL,
    UNIQUE (phase, position)
);

CREATE TABLE IF NOT EXISTS project_checklist_marks (
    card_id uuid NOT NULL REFERENCES project_cards (id) ON DELETE CASCADE,
    item_code text NOT NULL REFERENCES project_checklist_items (code),
    done boolean NOT NULL DEFAULT false,
    note text NOT NULL DEFAULT '',
    PRIMARY KEY (card_id, item_code)
);

INSERT INTO project_checklist_items (code, phase, position, title) VALUES
    ('s01', 'start', 1, 'Основание начала планирования проекта (утвержденный график запуска проектов; решение протокола)'),
    ('s02', 'start', 2, 'Цель проекта в приказе соответствует распоряжению и графику запуска проектов'),
    ('s03', 'start', 3, 'Сроки проекта в приказе соответствуют распоряжению и графику запуска проектов'),
    ('s04', 'start', 4, 'Бюджет проекта в приказе соответствует распоряжению и графику запуска проектов'),
    ('s05', 'start', 5, 'План проекта соответствует паспорту качества на окончательный план проекта, оптимизирован по срокам и затратам'),
    ('s06', 'start', 6, 'График движения денежных средств ДДС соответствует плану проекта и шаблону ДДС'),
    ('s07', 'start', 7, 'Бюджет проекта предоставлен'),
    ('s08', 'start', 8, 'Заключение финансовой службы предоставлено'),
    ('s09', 'start', 9, 'Презентация по началу проекта в Power Point соответствует утвержденному шаблону'),
    ('s10', 'start', 10, 'Базовый план проекта задан по результатам совещания'),
    ('s11', 'start', 11, 'Приказ о начале проекта подписан и передан в УД'),
    ('f01', 'finish', 1, 'Цель проекта в акте выполненных работ соответствует цели в приказе'),
    ('f02', 'finish', 2, 'Сроки проекта соответствуют акту выполненных работ'),
    ('f03', 'finish', 3, 'Бюджет проекта в акте выполненных работ соответствует бюджету в приказе'),
    ('f04', 'finish', 4, 'Фактический бюджет не превышает утвержденный бюджет в приказе'),
    ('f05', 'finish', 5, 'Заключение финансовой службы предоставлено'),
    ('f06', 'finish', 6, 'Презентация по закрытию проекта в Power Point соответствует утвержденному шаблону'),
    ('f07', 'finish', 7, 'Базовый план проекта задан по результатам совещания'),
    ('f08', 'finish', 8, 'Цель проекта достигнута/не достигнута'),
    ('f09', 'finish', 9, 'Увеличение срока относительно действующего приказа'),
    ('f10', 'finish', 10, 'Количество приказов на продление'),
    ('f11', 'finish', 11, 'Отклонение в днях от первоначального базового плана')
ON CONFLICT (code) DO NOTHING;

-- +goose Down
DROP TABLE IF EXISTS project_checklist_marks;
DROP TABLE IF EXISTS project_checklist_items;
