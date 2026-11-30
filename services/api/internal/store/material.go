package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func stimulationTaskIDs(data map[string]any) []string {
	if data == nil {
		return nil
	}
	flag, _ := data["material_stimulation"].(bool)
	if !flag {
		return nil
	}
	raw, ok := data["overdue_task_ids"].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		id, _ := item.(string)
		if id != "" {
			out = append(out, id)
		}
	}
	return out
}

func excuseMaterialOverdue(ctx context.Context, tx pgx.Tx, doc Document) error {
	ids := stimulationTaskIDs(doc.ProtocolData)
	if len(ids) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		UPDATE step_tasks
		SET overdue_excused = true
		WHERE id = ANY($1::uuid[])
	`, ids); err != nil {
		return err
	}
	return writeAudit(ctx, tx, doc.ID, doc.AuthorUserID, "изменение", "", "просрочка не учитывается", "руководитель не согласовал материальную стимуляцию")
}
