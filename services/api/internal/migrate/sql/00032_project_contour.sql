-- +goose Up
ALTER TABLE contour_grants
    DROP CONSTRAINT IF EXISTS contour_grants_business_domain_check;

ALTER TABLE contour_grants
    ADD CONSTRAINT contour_grants_business_domain_check
    CHECK (business_domain IN ('общий', 'продажи', 'закупки', 'производство', 'кб', 'качество', 'кадры', 'проекты'));

UPDATE documents d
SET business_domain = 'проекты'
FROM document_types t
WHERE t.id = d.type_id
  AND t.code IN (
    'график_запуска', 'распоряжение_о_начале', 'приказ_о_начале', 'приказ_об_изменении',
    'акт_проекта', 'бддс', 'заключение_фс'
  )
  AND d.business_domain <> 'проекты';

-- +goose Down
UPDATE documents d
SET business_domain = 'общий'
FROM document_types t
WHERE t.id = d.type_id
  AND t.code IN (
    'график_запуска', 'распоряжение_о_начале', 'приказ_о_начале', 'приказ_об_изменении',
    'акт_проекта', 'бддс', 'заключение_фс'
  )
  AND d.business_domain = 'проекты';

DELETE FROM contour_grants WHERE business_domain = 'проекты';

ALTER TABLE contour_grants
    DROP CONSTRAINT IF EXISTS contour_grants_business_domain_check;

ALTER TABLE contour_grants
    ADD CONSTRAINT contour_grants_business_domain_check
    CHECK (business_domain IN ('общий', 'продажи', 'закупки', 'производство', 'кб', 'качество', 'кадры'));
