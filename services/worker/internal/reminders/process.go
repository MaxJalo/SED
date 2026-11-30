package reminders

import (
	"context"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ProcessDue открывает напоминание автору в день срока контроля и закрывает его,
// если исполнение уже сдано. Напоминание не является шагом маршрута.
func ProcessDue(ctx context.Context, pool *pgxpool.Pool) {
	if _, err := pool.Exec(ctx, `
		UPDATE control_reminders r
		SET state = 'закрыто', closed_at = now()
		WHERE r.state = 'назначена'
		  AND EXISTS (
		    SELECT 1
		    FROM step_tasks t
		    JOIN route_steps s ON s.id = t.step_id
		    WHERE t.document_id = r.document_id
		      AND s.kind = 'execution'
		      AND t.state IN ('исполнено', 'ожидает_подтверждения')
		  )
	`); err != nil {
		log.Printf("control reminder close: %v", err)
		return
	}
	if _, err := pool.Exec(ctx, `
		UPDATE control_reminders r
		SET state = 'закрыто', closed_at = now()
		WHERE r.state = 'назначена'
		  AND r.task_id IS NOT NULL
		  AND NOT EXISTS (
		    SELECT 1 FROM step_tasks t
		    WHERE t.id = r.task_id AND t.state = 'назначена'
		  )
	`); err != nil {
		log.Printf("task reminder close: %v", err)
		return
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO control_reminders (id, document_id, assignee_user_id, step_id, task_id, state)
		SELECT gen_random_uuid(), t.document_id, t.assignee_user_id, s.id, t.id, 'назначена'
		FROM step_tasks t
		JOIN route_steps s ON s.id = t.step_id
		WHERE (
		    (t.remind_at IS NOT NULL AND t.remind_at <= now())
		    OR (s.remind_on IS NOT NULL AND s.remind_on <= CURRENT_DATE)
		  )
		  AND t.state = 'назначена'
		  AND t.assignee_user_id <> ''
		  AND NOT EXISTS (
		    SELECT 1 FROM control_reminders r
		    WHERE r.task_id = t.id AND r.state = 'назначена'
		  )
	`); err != nil {
		log.Printf("task reminder open: %v", err)
		return
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO control_reminders (id, document_id, assignee_user_id, state)
		SELECT gen_random_uuid(), d.id, d.author_user_id, 'назначена'
		FROM documents d
		WHERE d.control_due_date IS NOT NULL
		  AND d.control_due_date <= CURRENT_DATE
		  AND d.author_user_id <> ''
		  AND NOT EXISTS (
		    SELECT 1 FROM control_reminders r
		    WHERE r.document_id = d.id AND r.state = 'назначена'
		  )
		  AND NOT EXISTS (
		    SELECT 1
		    FROM step_tasks t
		    JOIN route_steps s ON s.id = t.step_id
		    WHERE t.document_id = d.id
		      AND s.kind = 'execution'
		      AND t.state IN ('исполнено', 'ожидает_подтверждения')
		  )
	`); err != nil {
		log.Printf("control reminder open: %v", err)
	}
}
