package desk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const offerReason = "срок подходит к концу, прошу перенести"
const methodText = "Метод материального стимулирования: при подтверждённой просрочке премия за период просрочки не начисляется. Если руководитель не согласует меру в течение 3 дней, решение проходит автоматически. Отказ руководителя означает, что просрочка не учитывается."

type person struct {
	UserID           string `json:"user_id"`
	FullName         string `json:"full_name"`
	OrganizationCode string `json:"organization_code"`
	ManagerID        string `json:"manager_id"`
}

// Process offers a deadline move one day before it and opens material-stimulation memos for overdue work.
func Process(ctx context.Context, pool *pgxpool.Pool) {
	if err := offerDueShifts(ctx, pool); err != nil {
		log.Printf("due shift offers: %v", err)
	}
	if err := autoApproveStimulation(ctx, pool); err != nil {
		log.Printf("material auto-approve: %v", err)
	}
	if err := openStimulation(ctx, pool); err != nil {
		log.Printf("material stimulation: %v", err)
	}
}

func offerDueShifts(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, `
		SELECT t.id::text, t.document_id::text, t.assignee_user_id, d.title, t.plan_due_at
		FROM step_tasks t
		JOIN route_steps s ON s.id = t.step_id
		JOIN documents d ON d.id = t.document_id
		WHERE s.kind = 'execution'
		  AND t.state = 'назначена'
		  AND NOT t.overdue_excused
		  AND t.plan_due_at IS NOT NULL
		  AND t.plan_due_at > now()
		  AND t.plan_due_at <= now() + interval '1 day'
		  AND NOT EXISTS (SELECT 1 FROM due_shift_offers o WHERE o.task_id = t.id)
		  AND NOT EXISTS (
		    SELECT 1 FROM due_extension_requests r
		    WHERE r.task_id = t.id AND r.status = 'ожидает'
		  )
		LIMIT 30
	`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type offer struct {
		taskID, docID, assignee, title string
		due                            time.Time
	}
	var batch []offer
	for rows.Next() {
		var item offer
		if err := rows.Scan(&item.taskID, &item.docID, &item.assignee, &item.title, &item.due); err != nil {
			return err
		}
		batch = append(batch, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range batch {
		proposed := item.due.UTC().Add(48 * time.Hour).Format("2006-01-02")
		if _, err := pool.Exec(ctx, `
			INSERT INTO due_shift_offers (task_id, proposed_due_at)
			VALUES ($1::uuid, $2::date)
			ON CONFLICT (task_id) DO NOTHING
		`, item.taskID, proposed); err != nil {
			return err
		}
		notify(ctx, item.assignee, "Срок через 1 день: "+item.title,
			"Заготовка переноса срока на "+proposed+". Причина: "+offerReason+".",
			item.docID, "due_shift_offer", item.taskID, proposed, offerReason)
	}
	return nil
}

func autoApproveStimulation(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, `
		UPDATE step_tasks t
		SET state = 'согласовано',
		    decided_at = now(),
		    comment = 'автосогласование: 3 дня без решения руководителя'
		FROM route_steps s, documents d
		WHERE t.step_id = s.id
		  AND d.id = t.document_id
		  AND s.kind = 'approval'
		  AND t.state = 'назначена'
		  AND d.subtype_code = 'материальная_стимуляция'
		  AND t.started_at <= now() - interval '3 days'
	`)
	return err
}

type overdueRow struct {
	taskID, org, assignee, title, reg string
	due                                time.Time
}

func openStimulation(ctx context.Context, pool *pgxpool.Pool) error {
	rows, err := pool.Query(ctx, `
		SELECT t.id::text, d.organization_code, t.assignee_user_id, d.title, COALESCE(d.reg_number, ''), t.plan_due_at
		FROM step_tasks t
		JOIN route_steps s ON s.id = t.step_id
		JOIN documents d ON d.id = t.document_id
		WHERE s.kind = 'execution'
		  AND t.state = 'назначена'
		  AND NOT t.overdue_excused
		  AND t.plan_due_at IS NOT NULL
		  AND t.plan_due_at < now()
		  AND d.subtype_code <> 'материальная_стимуляция'
		  AND NOT EXISTS (SELECT 1 FROM material_stimulation_items m WHERE m.task_id = t.id)
		LIMIT 80
	`)
	if err != nil {
		return err
	}
	defer rows.Close()
	grouped := map[string][]overdueRow{}
	for rows.Next() {
		var row overdueRow
		if err := rows.Scan(&row.taskID, &row.org, &row.assignee, &row.title, &row.reg, &row.due); err != nil {
			return err
		}
		key := row.org + "|" + row.assignee
		grouped[key] = append(grouped[key], row)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(grouped) == 0 {
		return nil
	}
	people, err := loadDirectory(ctx)
	if err != nil {
		log.Printf("material directory: %v", err)
		people = nil
	}
	byID := map[string]person{}
	for _, p := range people {
		byID[p.UserID] = p
	}
	var typeID string
	if err := pool.QueryRow(ctx, `SELECT id::text FROM document_types WHERE code = 'служебная_записка'`).Scan(&typeID); err != nil {
		return err
	}
	for _, items := range grouped {
		if err := openOne(ctx, pool, typeID, items, byID); err != nil {
			log.Printf("material memo %s: %v", items[0].assignee, err)
		}
	}
	return nil
}

func openOne(ctx context.Context, pool *pgxpool.Pool, typeID string, items []overdueRow, people map[string]person) error {
	first := items[0]
	employee := people[first.assignee]
	name := employee.FullName
	if name == "" {
		name = first.assignee
	}
	managerID := strings.TrimSpace(employee.ManagerID)
	var lines []string
	var taskIDs []string
	for _, item := range items {
		label := item.title
		if item.reg != "" {
			label = item.reg + " " + label
		}
		lines = append(lines, fmt.Sprintf("— %s, срок %s", label, item.due.UTC().Format("02.01.2006")))
		taskIDs = append(taskIDs, item.taskID)
	}
	body := "Сотрудник: " + name + "\nПросроченные задачи:\n" + strings.Join(lines, "\n") + "\n\n" + methodText
	payload, _ := json.Marshal(map[string]any{
		"material_stimulation": true,
		"overdue_task_ids":     taskIDs,
		"employee_user_id":     first.assignee,
		"manager_user_id":      managerID,
	})
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	due := time.Now().UTC().Add(72 * time.Hour)
	var docID, versionID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO documents (
			id, type_id, subtype_code, business_domain, organization_code, status, importance, title, body,
			addressee_user_id, addressee_department_code, counterparty_name, counterparty_inn, service_name,
			due_date, amount, author_user_id, customer_contract, protocol_data, route_started
		) VALUES (
			gen_random_uuid(), $1::uuid, 'материальная_стимуляция', 'общий', $2, 'На рассмотрении / согласовании', 'повышенная', $3, $4,
			$5, '', '', '', '',
			$6::date, NULL, 'robot-material', false, $7::jsonb, true
		) RETURNING id::text
	`, typeID, first.org, "Материальная стимуляция: "+name, body, first.assignee, due, payload).Scan(&docID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO document_versions (id, document_id, number, created_by)
		VALUES (gen_random_uuid(), $1::uuid, 1, 'robot-material') RETURNING id::text
	`, docID).Scan(&versionID); err != nil {
		return err
	}
	var routeID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO routes (id, type_id, document_id, is_template, status)
		VALUES (gen_random_uuid(), $1::uuid, $2::uuid, false, 'идёт')
		RETURNING id::text
	`, typeID, docID).Scan(&routeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET current_version_id = $2::uuid, route_instance_id = $3::uuid WHERE id = $1::uuid`, docID, versionID, routeID); err != nil {
		return err
	}
	if err := insertStep(ctx, tx, routeID, docID, versionID, "acknowledgment", first.assignee, "Ознакомление с просрочкой и методом стимуляции", false); err != nil {
		return err
	}
	if managerID != "" && managerID != first.assignee {
		if err := insertStep(ctx, tx, routeID, docID, versionID, "approval", managerID, "Согласование материальной стимуляции", true); err != nil {
			return err
		}
	}
	for _, id := range taskIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO material_stimulation_items (task_id, document_id)
			VALUES ($1::uuid, $2::uuid)
			ON CONFLICT (task_id) DO NOTHING
		`, id, docID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (id, document_id, user_id, action, from_state, to_state, reason)
		VALUES (gen_random_uuid(), $1::uuid, 'robot-material', 'создание', '', 'На рассмотрении / согласовании', 'робот материального стимулирования')
	`, docID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	notify(ctx, first.assignee, "Ознакомление: материальная стимуляция", body, docID, "material", "", "", "")
	if managerID != "" && managerID != first.assignee {
		notify(ctx, managerID, "Согласование: материальная стимуляция "+name, body, docID, "material", "", "", "")
	}
	return nil
}

func insertStep(ctx context.Context, tx pgx.Tx, routeID, docID, versionID, kind, assignee, caption string, stopOnReject bool) error {
	var stepID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO route_steps (
			id, route_id, order_no, kind, is_blocking, sla_enabled, due_days, assignee_user_id, caption, stop_on_reject
		) VALUES (
			gen_random_uuid(), $1::uuid, 1, $2, true, true, 3, $3, $4, $5
		) RETURNING id::text
	`, routeID, kind, assignee, caption, stopOnReject).Scan(&stepID); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO step_tasks (id, step_id, document_id, version_id, assignee_user_id, state, started_at, plan_due_at)
		VALUES (gen_random_uuid(), $1::uuid, $2::uuid, $3::uuid, $4, 'назначена', now(), now() + interval '3 days')
	`, stepID, docID, versionID, assignee)
	return err
}

func loadDirectory(ctx context.Context) ([]person, error) {
	base := os.Getenv("AUTH_BASE_URL")
	if base == "" {
		base = "http://temp-auth:8091"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/dev/directory", nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("directory %d", resp.StatusCode)
	}
	var out struct {
		Items []person `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out.Items, nil
}

func notify(ctx context.Context, recipient, title, body, documentID, kind, taskID, proposed, reason string) {
	if recipient == "" {
		return
	}
	base := os.Getenv("ORCH_BASE_URL")
	if base == "" {
		return
	}
	payload := map[string]string{
		"recipient_user_id":  recipient,
		"title":              title,
		"body":               body,
		"source_document_id": documentID,
		"kind":               kind,
		"task_id":            taskID,
		"proposed_due_at":    proposed,
		"reason":             reason,
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/api/v1/notifications", bytes.NewReader(raw))
	if err != nil {
		log.Printf("notify: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("notify: %v", err)
		return
	}
	resp.Body.Close()
}
