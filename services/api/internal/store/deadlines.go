package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func reminderCountsAsUrgent(kind string) bool {
	return kind != "напоминание"
}

func executionReportClosesChain(state string) bool {
	return state == "исполнено" || state == "ожидает_подтверждения"
}

func validateControlDue(controlRaw, officialRaw string) error {
	controlRaw = strings.TrimSpace(controlRaw)
	officialRaw = strings.TrimSpace(officialRaw)
	if controlRaw == "" {
		return nil
	}
	if officialRaw == "" {
		return fmt.Errorf("%w: сначала укажите официальный срок", ErrInvalid)
	}
	control, err := time.Parse("2006-01-02", controlRaw)
	if err != nil {
		return fmt.Errorf("%w: срок контроля должен быть в формате ГГГГ-ММ-ДД", ErrInvalid)
	}
	official, err := time.Parse("2006-01-02", officialRaw)
	if err != nil {
		return fmt.Errorf("%w: официальный срок должен быть в формате ГГГГ-ММ-ДД", ErrInvalid)
	}
	if !control.Before(official) {
		return fmt.Errorf("%w: срок контроля должен быть раньше официального срока", ErrInvalid)
	}
	return nil
}

func colleagueByID(colleagues []Colleague, userID string) (Colleague, bool) {
	for _, person := range colleagues {
		if person.UserID == userID {
			return person, true
		}
	}
	return Colleague{}, false
}

func hasRole(person Colleague, role string) bool {
	for _, item := range person.Roles {
		if item == role {
			return true
		}
	}
	return false
}

// OfficialDueApprover — начальник отдела автора. Если карточку завёл секретарь, согласует он.
func OfficialDueApprover(colleagues []Colleague, authorID string) string {
	author, ok := colleagueByID(colleagues, authorID)
	if !ok {
		return authorID
	}
	if hasRole(author, "clerk") {
		return author.UserID
	}
	if head := DepartmentHead(colleagues, author.DepartmentCode); head != "" {
		return head
	}
	return author.UserID
}

func (s *Store) setControlDue(ctx context.Context, tx pgx.Tx, actor Actor, doc Document, raw string) error {
	if actor.UserID != doc.AuthorUserID {
		return ErrForbidden
	}
	official := dueAudit(doc.DueDate)
	if err := validateControlDue(raw, official); err != nil {
		return err
	}
	raw = strings.TrimSpace(raw)
	var parsed *time.Time
	if raw != "" {
		day, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return fmt.Errorf("%w: срок контроля должен быть в формате ГГГГ-ММ-ДД", ErrInvalid)
		}
		parsed = &day
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET control_due_date = $2, updated_at = now() WHERE id = $1::uuid`, doc.ID, parsed); err != nil {
		return err
	}
	var next *string
	if parsed != nil {
		formatted := parsed.Format("2006-01-02")
		next = &formatted
	}
	return auditField(ctx, tx, doc.ID, actor.UserID, "срок контроля", dueAudit(doc.ControlDueDate), dueAudit(next))
}

func clearControlIfNotBefore(ctx context.Context, tx pgx.Tx, docID, actorID, official string, current *string) error {
	currentRaw := dueAudit(current)
	if currentRaw == "" {
		return nil
	}
	if err := validateControlDue(currentRaw, official); err == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET control_due_date = NULL, updated_at = now() WHERE id = $1::uuid`, docID); err != nil {
		return err
	}
	return writeAudit(ctx, tx, docID, actorID, "изменение", currentRaw, "", "срок контроля")
}

func applyOfficialDue(ctx context.Context, tx pgx.Tx, docID, actorID string, newDue time.Time, reason string) error {
	var oldDue, control *time.Time
	if err := tx.QueryRow(ctx, `SELECT due_date, control_due_date FROM documents WHERE id = $1::uuid`, docID).Scan(&oldDue, &control); err != nil {
		return err
	}
	day := time.Date(newDue.Year(), newDue.Month(), newDue.Day(), 0, 0, 0, 0, time.UTC)
	if _, err := tx.Exec(ctx, `UPDATE documents SET due_date = $2, updated_at = now() WHERE id = $1::uuid`, docID, day); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE step_tasks t
		SET plan_due_at = $2
		FROM route_steps s
		WHERE t.step_id = s.id
		  AND t.document_id = $1::uuid
		  AND s.kind = 'execution'
		  AND t.state IN ('назначена', 'ожидает_подтверждения')
	`, docID, newDue); err != nil {
		return err
	}
	formatted := day.Format("2006-01-02")
	if err := writeAudit(ctx, tx, docID, actorID, "перенос_срока", formatDueForAudit(oldDue), formatted, reason); err != nil {
		return err
	}
	var controlText *string
	if control != nil {
		text := control.Format("2006-01-02")
		controlText = &text
	}
	return clearControlIfNotBefore(ctx, tx, docID, actorID, formatted, controlText)
}

func closeExecutionSiblings(ctx context.Context, tx pgx.Tx, stepID, keepTaskID string) error {
	_, err := tx.Exec(ctx, `
		UPDATE step_tasks
		SET state = 'снята',
		    decided_at = now(),
		    comment = CASE WHEN COALESCE(comment, '') = '' THEN 'закрыто сдачей другого исполнителя' ELSE comment END
		WHERE step_id = $1::uuid AND id <> $2::uuid AND state = 'назначена'
	`, stepID, keepTaskID)
	return err
}

func closeControlReminder(ctx context.Context, tx pgx.Tx, docID string) error {
	_, err := tx.Exec(ctx, `
		UPDATE control_reminders
		SET state = 'закрыто', closed_at = now()
		WHERE document_id = $1::uuid AND state = 'назначена'
	`, docID)
	return err
}

func (s *Store) DueShiftTaskID(ctx context.Context, actor Actor, docID string) (string, error) {
	var own string
	err := s.pool.QueryRow(ctx, `
		SELECT t.id::text
		FROM step_tasks t
		JOIN route_steps s ON s.id = t.step_id
		WHERE t.document_id = $1::uuid
		  AND t.assignee_user_id = $2
		  AND s.kind = 'execution'
		  AND t.state = 'назначена'
		LIMIT 1
	`, docID, actor.UserID).Scan(&own)
	if err == nil {
		return own, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	var protocolAuthor bool
	if err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM document_links l
			JOIN documents proto ON proto.id = l.from_document_id
			WHERE l.to_document_id = $1::uuid
			  AND l.link_type = 'пункт_протокола'
			  AND proto.author_user_id = $2
		)
	`, docID, actor.UserID).Scan(&protocolAuthor); err != nil {
		return "", err
	}
	if !protocolAuthor {
		return "", ErrForbidden
	}
	var anyTask string
	err = s.pool.QueryRow(ctx, `
		SELECT t.id::text
		FROM step_tasks t
		JOIN route_steps s ON s.id = t.step_id
		WHERE t.document_id = $1::uuid AND s.kind = 'execution' AND t.state = 'назначена'
		LIMIT 1
	`, docID).Scan(&anyTask)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("%w: нет открытого исполнения", ErrConflict)
	}
	return anyTask, err
}

func (s *Store) AttachDueRights(ctx context.Context, actor Actor, colleagues []Colleague, doc *Document) error {
	doc.DueApproverUserID = OfficialDueApprover(colleagues, doc.AuthorUserID)
	if doc.DueDate == nil || strings.TrimSpace(*doc.DueDate) == "" || doc.DueApproverUserID == actor.UserID {
		return nil
	}
	taskID, err := s.DueShiftTaskID(ctx, actor, doc.ID)
	if err != nil {
		if errors.Is(err, ErrForbidden) || errors.Is(err, ErrConflict) {
			return nil
		}
		return err
	}
	doc.CanRequestDueShift = taskID != ""
	doc.DueShiftTaskID = taskID
	return nil
}

func (s *Store) SetOfficialDue(ctx context.Context, actor Actor, colleagues []Colleague, docID, rawDue, reason string) (Document, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return Document{}, fmt.Errorf("%w: укажите причину переноса срока", ErrInvalid)
	}
	newDue, err := parseDeadlineInput(rawDue)
	if err != nil {
		return Document{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Document{}, err
	}
	defer tx.Rollback(ctx)
	doc, err := loadDocument(ctx, tx, docID, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return Document{}, err
	}
	if doc.OrganizationCode != actor.OrganizationCode {
		return Document{}, ErrForbidden
	}
	if OfficialDueApprover(colleagues, doc.AuthorUserID) != actor.UserID && !actor.has("admin") {
		return Document{}, ErrForbidden
	}
	if err := applyOfficialDue(ctx, tx, doc.ID, actor.UserID, newDue, reason); err != nil {
		return Document{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Document{}, err
	}
	return loadDocument(ctx, s.pool, docID, actor.UserID, actor.DepartmentCode)
}

func (s *Store) openControlReminders(ctx context.Context, actor Actor, cursorTime time.Time, cursorID string, limit int) ([]TaskInfo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id::text, d.id::text, d.title, dt.code, dt.name, COALESCE(d.reg_number, ''), d.status, d.author_user_id,
		       r.assignee_user_id, r.opened_at, COALESCE(t.remind_at::date, s.remind_on, d.control_due_date)
		FROM control_reminders r
		JOIN documents d ON d.id = r.document_id
		JOIN document_types dt ON dt.id = d.type_id
		LEFT JOIN route_steps s ON s.id = r.step_id
		LEFT JOIN step_tasks t ON t.id = r.task_id
		WHERE r.assignee_user_id = $1
		  AND r.state = 'назначена'
		  AND d.organization_code = $2
		  AND (
		    $3::timestamptz IS NULL
		    OR (r.opened_at, r.id) < ($3::timestamptz, $4::uuid)
		  )
		ORDER BY r.opened_at DESC, r.id DESC
		LIMIT $5
	`, actor.UserID, actor.OrganizationCode, nullTime(cursorTime), nullUUID(cursorID), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []TaskInfo
	for rows.Next() {
		var item TaskInfo
		var opened time.Time
		var control *time.Time
		if err := rows.Scan(
			&item.ID, &item.DocumentID, &item.Title, &item.TypeCode, &item.TypeName, &item.RegNumber, &item.DocumentStatus, &item.AuthorUserID,
			&item.AssigneeUserID, &opened, &control,
		); err != nil {
			return nil, err
		}
		item.Kind = "напоминание"
		item.State = "назначена"
		item.StartedAt = &opened
		if control != nil {
			stamp := time.Date(control.Year(), control.Month(), control.Day(), 17, 0, 0, 0, time.UTC)
			item.PlanDueAt = &stamp
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) pendingDueShiftTasks(ctx context.Context, actor Actor, limit int) ([]TaskInfo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id::text, d.id::text, d.title, dt.code, dt.name, COALESCE(d.reg_number, ''), d.status,
		       r.requested_by, r.reason, r.proposed_due_at, r.created_at
		FROM due_extension_requests r
		JOIN documents d ON d.id = r.document_id
		JOIN document_types dt ON dt.id = d.type_id
		WHERE (r.approver_user_id = $1 OR r.author_user_id = $1)
		  AND r.requested_by <> $1
		  AND d.organization_code = $2
		  AND r.status = 'ожидает'
		ORDER BY r.created_at DESC, r.id DESC
		LIMIT $3
	`, actor.UserID, actor.OrganizationCode, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []TaskInfo
	for rows.Next() {
		var item TaskInfo
		var proposed, created time.Time
		if err := rows.Scan(
			&item.ID, &item.DocumentID, &item.Title, &item.TypeCode, &item.TypeName, &item.RegNumber, &item.DocumentStatus,
			&item.AuthorUserID, &item.Comment, &proposed, &created,
		); err != nil {
			return nil, err
		}
		item.Kind = "перенос_срока"
		item.State = "назначена"
		item.AssigneeUserID = actor.UserID
		item.StartedAt = &created
		item.PlanDueAt = &proposed
		item.PendingDueExtension = true
		items = append(items, item)
	}
	return items, rows.Err()
}
