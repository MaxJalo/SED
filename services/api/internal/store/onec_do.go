package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	DirectionAssistantCaption = "Помощник по направлению"
	DirectionDirectorCaption  = "Руководитель направления"
	ErrMsgProtocolLocked      = "протокол закрыт новым протоколом, доступна только печать"
)

type DirectionInfo struct {
	Code             string `json:"code"`
	OrganizationCode string `json:"organization_code"`
	Name             string `json:"name"`
	DirectorName     string `json:"director_name"`
	DirectorUserID   string `json:"director_user_id"`
	AssistantUserID  string `json:"assistant_user_id"`
	HasApprovers     bool   `json:"has_approvers"`
	SortOrder        int    `json:"sort_order"`
}

type UpdateDirectionInput struct {
	DirectorName    *string `json:"director_name"`
	DirectorUserID  *string `json:"director_user_id"`
	AssistantUserID *string `json:"assistant_user_id"`
}

type TopicInfo struct {
	ID               string    `json:"id"`
	OrganizationCode string    `json:"organization_code"`
	Title            string    `json:"title"`
	CreatedBy        string    `json:"created_by,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

type DueExtensionRequest struct {
	ID                string     `json:"id"`
	TaskID            string     `json:"task_id"`
	DocumentID        string     `json:"document_id"`
	DocumentTitle     string     `json:"document_title"`
	DocumentRegNumber string     `json:"document_reg_number,omitempty"`
	StepKind          string     `json:"step_kind"`
	RequestedBy       string     `json:"requested_by"`
	AuthorUserID      string     `json:"author_user_id"`
	ApproverUserID    string     `json:"approver_user_id,omitempty"`
	OldDueAt          *time.Time `json:"old_due_at,omitempty"`
	ProposedDueAt     time.Time  `json:"proposed_due_at"`
	ApprovedDueAt     *time.Time `json:"approved_due_at,omitempty"`
	Reason            string     `json:"reason"`
	ResponseComment   string     `json:"response_comment,omitempty"`
	Status            string     `json:"status"`
	CreatedAt         time.Time  `json:"created_at"`
	DecidedAt         *time.Time `json:"decided_at,omitempty"`
}

type DueExtensionList struct {
	Items                []DueExtensionRequest `json:"items"`
	PendingCount         int                   `json:"pending_count"`
	PendingToAuthorCount int                   `json:"pending_to_author_count"`
	PendingMineCount     int                   `json:"pending_mine_count"`
}

type RequestDueExtensionInput struct {
	ProposedDueAt string `json:"proposed_due_at"`
	Reason        string `json:"reason"`
}

type DecideDueExtensionInput struct {
	Decision string `json:"decision"` // "approve" | "reject"
	NewDueAt string `json:"new_due_at"`
	Comment  string `json:"comment"`
}

type HideControlTasksInput struct {
	TaskIDs []string `json:"task_ids"`
	HideAll bool     `json:"hide_all"`
}

type ProtocolActionInput struct {
	Action          string   `json:"action"` // "shift_due" | "close_tasks"
	AssigneeUserIDs []string `json:"assignee_user_ids"`
	NewDueDate      string   `json:"new_due_date"`
	Reason          string   `json:"reason"`
}

func (s *Store) ListDirections(ctx context.Context, _ Actor) ([]DirectionInfo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT code, organization_code, name, director_name, director_user_id, assistant_user_id, has_approvers, sort_order
		FROM document_directions
		ORDER BY sort_order, name
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []DirectionInfo{}
	for rows.Next() {
		var d DirectionInfo
		if err := rows.Scan(
			&d.Code, &d.OrganizationCode, &d.Name, &d.DirectorName,
			&d.DirectorUserID, &d.AssistantUserID, &d.HasApprovers, &d.SortOrder,
		); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

func loadDirection(ctx context.Context, q querier, code string) (DirectionInfo, error) {
	var d DirectionInfo
	err := q.QueryRow(ctx, `
		SELECT code, organization_code, name, director_name, director_user_id, assistant_user_id, has_approvers, sort_order
		FROM document_directions
		WHERE code = $1
	`, strings.TrimSpace(code)).Scan(
		&d.Code, &d.OrganizationCode, &d.Name, &d.DirectorName,
		&d.DirectorUserID, &d.AssistantUserID, &d.HasApprovers, &d.SortOrder,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return DirectionInfo{}, ErrNotFound
	}
	return d, err
}

func (s *Store) UpdateDirection(ctx context.Context, actor Actor, code string, in UpdateDirectionInput) (DirectionInfo, error) {
	if !actor.has("admin") {
		return DirectionInfo{}, ErrForbidden
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return DirectionInfo{}, fmt.Errorf("%w: укажите код направления", ErrInvalid)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DirectionInfo{}, err
	}
	defer tx.Rollback(ctx)

	prev, err := loadDirection(ctx, tx, code)
	if err != nil {
		return DirectionInfo{}, err
	}
	dirName := prev.DirectorName
	if in.DirectorName != nil {
		dirName = strings.TrimSpace(*in.DirectorName)
	}
	dirUser := prev.DirectorUserID
	if in.DirectorUserID != nil {
		dirUser = strings.TrimSpace(*in.DirectorUserID)
	}
	asstUser := prev.AssistantUserID
	if in.AssistantUserID != nil {
		asstUser = strings.TrimSpace(*in.AssistantUserID)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE document_directions
		SET director_name = $2,
		    director_user_id = $3,
		    assistant_user_id = $4
		WHERE code = $1
	`, code, dirName, dirUser, asstUser); err != nil {
		return DirectionInfo{}, err
	}

	next, err := loadDirection(ctx, tx, code)
	if err != nil {
		return DirectionInfo{}, err
	}
	prevSummary := fmt.Sprintf("director=%s(%s), assistant=%s", prev.DirectorName, prev.DirectorUserID, prev.AssistantUserID)
	nextSummary := fmt.Sprintf("director=%s(%s), assistant=%s", next.DirectorName, next.DirectorUserID, next.AssistantUserID)
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (id, document_id, user_id, action, from_state, to_state, reason)
		VALUES (gen_random_uuid(), NULL, $1, 'направление', $2, $3, $4)
	`, actor.UserID, prevSummary, nextSummary, code); err != nil {
		return DirectionInfo{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return DirectionInfo{}, err
	}
	return next, nil
}

func ensureDraftRouteInstance(ctx context.Context, tx pgx.Tx, doc Document) (string, error) {
	if doc.RouteInstanceID != nil && *doc.RouteInstanceID != "" {
		return *doc.RouteInstanceID, nil
	}
	var tplID string
	err := tx.QueryRow(ctx, `
		SELECT r.id::text
		FROM routes r
		JOIN document_types t ON t.id = r.type_id
		WHERE t.code = $1 AND r.is_template = true AND r.status = 'действует'
		LIMIT 1
	`, doc.TypeCode).Scan(&tplID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var routeID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO routes (id, type_id, document_id, template_id, is_template, status)
		SELECT gen_random_uuid(), type_id, $2::uuid, id, false, 'черновик'
		FROM routes WHERE id = $1::uuid
		RETURNING id::text
	`, tplID, doc.ID).Scan(&routeID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO route_steps (
			id, route_id, order_no, parallel_group, join_mode, stop_on_reject, allow_early_sign,
			per_file_approval, is_mandatory, is_order_locked, kind, caption, is_blocking, sla_enabled,
			due_days, condition_rule, assignee_role, assignee_user_id, assignee_position, is_affirmation, spawns
		)
		SELECT gen_random_uuid(), $2::uuid, order_no, parallel_group, join_mode, stop_on_reject, allow_early_sign,
		       per_file_approval, is_mandatory, is_order_locked, kind, caption, is_blocking, sla_enabled,
		       due_days, condition_rule, assignee_role, assignee_user_id, assignee_position, is_affirmation, spawns
		FROM route_steps WHERE route_id = $1::uuid
	`, tplID, routeID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET route_instance_id = $2::uuid WHERE id = $1::uuid`, doc.ID, routeID); err != nil {
		return "", err
	}
	return routeID, nil
}

func compactRouteStepOrders(ctx context.Context, tx pgx.Tx, routeID string) error {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT order_no
		FROM route_steps
		WHERE route_id = $1::uuid
		ORDER BY order_no
	`, routeID)
	if err != nil {
		return err
	}
	var orders []int
	for rows.Next() {
		var n int
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return err
		}
		orders = append(orders, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	sort.Ints(orders)
	for idx, oldOrder := range orders {
		want := idx + 1
		if oldOrder != want {
			if _, err := tx.Exec(ctx, `
				UPDATE route_steps
				SET order_no = $3
				WHERE route_id = $1::uuid AND order_no = $2
			`, routeID, oldOrder, want); err != nil {
				return err
			}
		}
	}
	return nil
}

func applyDirectionToDraftRoute(ctx context.Context, tx pgx.Tx, routeID, directionCode, authorID string) error {
	if strings.TrimSpace(routeID) == "" {
		return nil
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM route_steps
		WHERE route_id = $1::uuid
		  AND caption IN ($2, $3)
		  AND NOT EXISTS (SELECT 1 FROM step_tasks st WHERE st.step_id = route_steps.id)
	`, routeID, DirectionAssistantCaption, DirectionDirectorCaption); err != nil {
		return err
	}
	if err := compactRouteStepOrders(ctx, tx, routeID); err != nil {
		return err
	}

	directionCode = strings.TrimSpace(directionCode)
	if directionCode == "" {
		return nil
	}
	dir, err := loadDirection(ctx, tx, directionCode)
	if errors.Is(err, ErrNotFound) {
		return fmt.Errorf("%w: неизвестное направление %s", ErrInvalid, directionCode)
	}
	if err != nil {
		return err
	}
	if !dir.HasApprovers {
		return nil
	}

	var insertAt *int
	for _, query := range []string{
		`SELECT MIN(order_no) FROM route_steps WHERE route_id = $1::uuid AND kind = 'signing'`,
		`SELECT MIN(order_no) FROM route_steps WHERE route_id = $1::uuid AND kind = 'resolution'`,
		`SELECT MIN(order_no) FROM route_steps WHERE route_id = $1::uuid AND kind IN ('execution', 'acknowledgment')`,
	} {
		if err := tx.QueryRow(ctx, query, routeID).Scan(&insertAt); err != nil {
			return err
		}
		if insertAt != nil {
			break
		}
	}
	pos := 1
	if insertAt != nil {
		pos = *insertAt
		if _, err := tx.Exec(ctx, `
			UPDATE route_steps
			SET order_no = order_no + 2
			WHERE route_id = $1::uuid AND order_no >= $2
		`, routeID, pos); err != nil {
			return err
		}
	} else {
		var maxOrd int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(order_no), 0) FROM route_steps WHERE route_id = $1::uuid`, routeID).Scan(&maxOrd); err != nil {
			return err
		}
		pos = maxOrd + 1
	}

	assistantUID := strings.TrimSpace(dir.AssistantUserID)
	if assistantUID != "" && assistantUID == authorID {
		assistantUID = ""
	}
	directorUID := strings.TrimSpace(dir.DirectorUserID)
	if directorUID != "" && directorUID == authorID {
		directorUID = ""
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO route_steps (
			id, route_id, order_no, parallel_group, join_mode, stop_on_reject, allow_early_sign,
			per_file_approval, is_mandatory, is_order_locked, kind, caption, is_blocking, sla_enabled,
			due_days, condition_rule, assignee_role, assignee_user_id
		) VALUES (
			gen_random_uuid(), $1::uuid, $2, NULL, 'all', true, false,
			false, true, false, 'approval', $3, true, true,
			2, '', 'clerk', NULLIF($4, '')
		)
	`, routeID, pos, DirectionAssistantCaption, assistantUID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO route_steps (
			id, route_id, order_no, parallel_group, join_mode, stop_on_reject, allow_early_sign,
			per_file_approval, is_mandatory, is_order_locked, kind, caption, is_blocking, sla_enabled,
			due_days, condition_rule, assignee_role, assignee_user_id
		) VALUES (
			gen_random_uuid(), $1::uuid, $2, NULL, 'all', true, false,
			false, false, false, 'approval', $3, true, true,
			2, '', 'manager', NULLIF($4, '')
		)
	`, routeID, pos+1, DirectionDirectorCaption, directorUID); err != nil {
		return err
	}
	return nil
}

// meetingOrProtocolParticipantSQL returns a SQL predicate checking whether userParam (e.g. "$3")
// is a participant in a meeting or protocol linked to document alias docAlias (e.g. "d").
func meetingOrProtocolParticipantSQL(docAlias, userParam string) string {
	return fmt.Sprintf(`(
		EXISTS (
			SELECT 1 FROM calendar_events ce
			LEFT JOIN work_grids mg ON mg.owner_kind = 'meeting' AND mg.owner_id = ce.id
			WHERE ce.protocol_document_id = %[1]s.id
			  AND (
			    ce.owner_user_id = %[2]s
			    OR ce.organizer_user_id = %[2]s
			    OR EXISTS (
			      SELECT 1 FROM jsonb_array_elements(
			        CASE WHEN jsonb_typeof(ce.protocol_draft->'participants') = 'array' THEN ce.protocol_draft->'participants' ELSE '[]'::jsonb END
			      ) mp WHERE mp->>'user_id' = %[2]s
			    )
			    OR EXISTS (
			      SELECT 1 FROM jsonb_array_elements_text(
			        CASE WHEN jsonb_typeof(ce.watch_user_ids) = 'array' THEN ce.watch_user_ids ELSE '[]'::jsonb END
			      ) mw WHERE mw = %[2]s
			    )
			    OR EXISTS (
			      SELECT 1 FROM jsonb_array_elements(
			        CASE WHEN jsonb_typeof(mg.rows) = 'array' THEN mg.rows ELSE '[]'::jsonb END
			      ) mr WHERE mr->>'user_id' = %[2]s
			    )
			  )
		)
		OR %[1]s.protocol_data->>'chairperson_user_id' = %[2]s
		OR EXISTS (
			SELECT 1 FROM jsonb_array_elements(
			  CASE WHEN jsonb_typeof(%[1]s.protocol_data->'attendees') = 'array' THEN %[1]s.protocol_data->'attendees' ELSE '[]'::jsonb END
			) pa WHERE pa->>'user_id' = %[2]s
		)
		OR EXISTS (
			SELECT 1 FROM jsonb_array_elements(
			  CASE WHEN jsonb_typeof(%[1]s.protocol_data->'participants') = 'array' THEN %[1]s.protocol_data->'participants' ELSE '[]'::jsonb END
			) pp WHERE pp->>'user_id' = %[2]s
		)
	)`, docAlias, userParam)
}

func (s *Store) ListTopics(ctx context.Context, actor Actor) ([]TopicInfo, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, organization_code, title, created_by, created_at
		FROM (
			SELECT DISTINCT ON (LOWER(title)) id, organization_code, title, created_by, created_at
			FROM document_topics
			WHERE LOWER(organization_code) = LOWER($1) OR LOWER(organization_code) = 'org-01'
			ORDER BY LOWER(title), CASE WHEN LOWER(organization_code) = LOWER($1) THEN 0 ELSE 1 END
		) sub
		ORDER BY title
	`, actor.OrganizationCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []TopicInfo{}
	for rows.Next() {
		var t TopicInfo
		if err := rows.Scan(&t.ID, &t.OrganizationCode, &t.Title, &t.CreatedBy, &t.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

func (s *Store) CreateTopic(ctx context.Context, actor Actor, title string) (TopicInfo, error) {
	if !actor.isWorker() && !actor.hasAnyContour(ContourLevelLead) {
		return TopicInfo{}, ErrForbidden
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return TopicInfo{}, fmt.Errorf("%w: укажите название темы", ErrInvalid)
	}
	if len([]rune(title)) > 200 {
		return TopicInfo{}, fmt.Errorf("%w: название темы слишком длинное", ErrInvalid)
	}
	var item TopicInfo
	err := s.pool.QueryRow(ctx, `
		INSERT INTO document_topics (id, organization_code, title, created_by)
		VALUES (gen_random_uuid(), $1, $2, $3)
		ON CONFLICT (organization_code, title)
		DO UPDATE SET title = EXCLUDED.title
		RETURNING id::text, organization_code, title, created_by, created_at
	`, actor.OrganizationCode, title, actor.UserID).Scan(
		&item.ID, &item.OrganizationCode, &item.Title, &item.CreatedBy, &item.CreatedAt,
	)
	return item, err
}

func parseDeadlineInput(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if d, err := time.Parse("2006-01-02", raw); err == nil {
		return time.Date(d.Year(), d.Month(), d.Day(), 17, 0, 0, 0, time.UTC), nil
	}
	if ts, err := time.Parse(time.RFC3339, raw); err == nil {
		return ts.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("%w: дата должна быть в формате ГГГГ-ММ-ДД", ErrInvalid)
}

func defaultProposedDue(oldDue *time.Time, now time.Time) time.Time {
	if oldDue != nil && !oldDue.IsZero() {
		return oldDue.UTC().Add(48 * time.Hour)
	}
	return now.UTC().Add(48 * time.Hour)
}

func formatDueForAudit(t *time.Time) string {
	if t == nil || t.IsZero() {
		return "без срока"
	}
	return t.UTC().Format("2006-01-02")
}

func (s *Store) RequestDueExtension(ctx context.Context, actor Actor, colleagues []Colleague, taskID string, in RequestDueExtensionInput) (DueExtensionRequest, []Effect, error) {
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return DueExtensionRequest{}, nil, fmt.Errorf("%w: укажите причину переноса срока", ErrInvalid)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DueExtensionRequest{}, nil, err
	}
	defer tx.Rollback(ctx)

	var docID, assignee, state, authorID, orgCode, docTitle, regNum, stepKind string
	var oldDue *time.Time
	err = tx.QueryRow(ctx, `
		SELECT t.document_id::text, t.assignee_user_id, t.state, t.plan_due_at,
		       d.author_user_id, d.organization_code, d.title, COALESCE(d.reg_number, ''), s.kind
		FROM step_tasks t
		JOIN documents d ON d.id = t.document_id
		JOIN route_steps s ON s.id = t.step_id
		WHERE t.id = $1::uuid
	`, taskID).Scan(&docID, &assignee, &state, &oldDue, &authorID, &orgCode, &docTitle, &regNum, &stepKind)
	if errors.Is(err, pgx.ErrNoRows) {
		return DueExtensionRequest{}, nil, ErrNotFound
	}
	if err != nil {
		return DueExtensionRequest{}, nil, err
	}
	if orgCode != actor.OrganizationCode || stepKind != "execution" || state != "назначена" {
		return DueExtensionRequest{}, nil, ErrForbidden
	}
	var protocolAuthor bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM document_links l
			JOIN documents proto ON proto.id = l.from_document_id
			WHERE l.to_document_id = $1::uuid
			  AND l.link_type = 'пункт_протокола'
			  AND proto.author_user_id = $2
		)
	`, docID, actor.UserID).Scan(&protocolAuthor); err != nil {
		return DueExtensionRequest{}, nil, err
	}
	if assignee != actor.UserID && !protocolAuthor {
		return DueExtensionRequest{}, nil, ErrForbidden
	}
	approverID := authorID
	if approverID == actor.UserID {
		return DueExtensionRequest{}, nil, fmt.Errorf("%w: согласующий меняет срок сразу", ErrInvalid)
	}
	var hasPending bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM due_extension_requests
			WHERE task_id = $1::uuid AND status = 'ожидает'
		)
	`, taskID).Scan(&hasPending); err != nil {
		return DueExtensionRequest{}, nil, err
	}
	if hasPending {
		return DueExtensionRequest{}, nil, fmt.Errorf("%w: по задаче уже ожидает рассмотрения запрос на перенос срока", ErrConflict)
	}

	var proposed time.Time
	if strings.TrimSpace(in.ProposedDueAt) == "" {
		proposed = defaultProposedDue(oldDue, time.Now().UTC())
	} else {
		proposed, err = parseDeadlineInput(in.ProposedDueAt)
		if err != nil {
			return DueExtensionRequest{}, nil, err
		}
	}

	var out DueExtensionRequest
	err = tx.QueryRow(ctx, `
		INSERT INTO due_extension_requests (
			id, task_id, document_id, requested_by, author_user_id, approver_user_id, old_due_at, proposed_due_at, reason, status
		) VALUES (
			gen_random_uuid(), $1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, 'ожидает'
		)
		RETURNING id::text, task_id::text, document_id::text, requested_by, author_user_id, approver_user_id,
		          old_due_at, proposed_due_at, approved_due_at, reason, response_comment, status, created_at, decided_at
	`, taskID, docID, actor.UserID, authorID, approverID, oldDue, proposed, reason).Scan(
		&out.ID, &out.TaskID, &out.DocumentID, &out.RequestedBy, &out.AuthorUserID, &out.ApproverUserID,
		&out.OldDueAt, &out.ProposedDueAt, &out.ApprovedDueAt, &out.Reason, &out.ResponseComment,
		&out.Status, &out.CreatedAt, &out.DecidedAt,
	)
	if err != nil {
		return DueExtensionRequest{}, nil, err
	}
	out.DocumentTitle = docTitle
	out.DocumentRegNumber = regNum
	out.StepKind = stepKind

	if err := writeAudit(ctx, tx, docID, actor.UserID, "перенос_срока", formatDueForAudit(oldDue), "запрос до "+proposed.Format("2006-01-02"), reason); err != nil {
		return DueExtensionRequest{}, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return DueExtensionRequest{}, nil, err
	}
	var effects []Effect
	if approverID != "" && approverID != actor.UserID {
		effects = append(effects, Effect{
			Kind:       "notification",
			DocumentID: docID,
			TaskID:     taskID,
			AssigneeID: approverID,
			Title:      "Согласование переноса срока: " + docTitle,
			Due:        proposed,
			NoteKind:   "due_shift_request",
			Reason:     reason,
		})
	}
	return out, effects, nil
}

func (s *Store) ListDueExtensions(ctx context.Context, actor Actor, scope, docID, status string) (DueExtensionList, error) {
	scope = strings.TrimSpace(scope)
	switch scope {
	case "", "all", "to_author", "mine":
	default:
		return DueExtensionList{}, fmt.Errorf("%w: неизвестный фильтр scope %s", ErrInvalid, scope)
	}
	docID = strings.TrimSpace(docID)
	status = strings.TrimSpace(status)

	var res DueExtensionList
	res.Items = []DueExtensionRequest{}

	if err := s.pool.QueryRow(ctx, `
		SELECT
		  COUNT(*) FILTER (WHERE (r.approver_user_id = $1 OR r.author_user_id = $1) AND r.requested_by <> $1 AND r.status = 'ожидает'),
		  COUNT(*) FILTER (WHERE r.requested_by = $1 AND r.status = 'ожидает')
		FROM due_extension_requests r
		JOIN documents d ON d.id = r.document_id
		WHERE d.organization_code = $2
	`, actor.UserID, actor.OrganizationCode).Scan(&res.PendingToAuthorCount, &res.PendingMineCount); err != nil {
		return res, err
	}
	switch scope {
	case "to_author":
		res.PendingCount = res.PendingToAuthorCount
	case "mine":
		res.PendingCount = res.PendingMineCount
	default:
		res.PendingCount = res.PendingToAuthorCount + res.PendingMineCount
	}

	rows, err := s.pool.Query(ctx, `
		SELECT r.id::text, r.task_id::text, r.document_id::text, d.title, COALESCE(d.reg_number, ''), s.kind,
		       r.requested_by, r.author_user_id, r.approver_user_id, r.old_due_at, r.proposed_due_at, r.approved_due_at,
		       r.reason, r.response_comment, r.status, r.created_at, r.decided_at
		FROM due_extension_requests r
		JOIN documents d ON d.id = r.document_id
		JOIN step_tasks t ON t.id = r.task_id
		JOIN route_steps s ON s.id = t.step_id
		WHERE d.organization_code = $1
		  AND (
		    ($2 = 'to_author' AND (r.approver_user_id = $3 OR r.author_user_id = $3) AND r.requested_by <> $3)
		    OR ($2 = 'mine' AND r.requested_by = $3)
		    OR ($2 IN ('', 'all') AND (r.approver_user_id = $3 OR r.requested_by = $3))
		  )
		  AND ($4::text = '' OR r.document_id = NULLIF($4, '')::uuid)
		  AND ($5::text = '' OR r.status = $5)
		ORDER BY CASE WHEN r.status = 'ожидает' THEN 0 ELSE 1 END, r.created_at DESC
		LIMIT 100
	`, actor.OrganizationCode, scope, actor.UserID, docID, status)
	if err != nil {
		return res, err
	}
	defer rows.Close()
	for rows.Next() {
		var item DueExtensionRequest
		if err := rows.Scan(
			&item.ID, &item.TaskID, &item.DocumentID, &item.DocumentTitle, &item.DocumentRegNumber, &item.StepKind,
			&item.RequestedBy, &item.AuthorUserID, &item.ApproverUserID, &item.OldDueAt, &item.ProposedDueAt, &item.ApprovedDueAt,
			&item.Reason, &item.ResponseComment, &item.Status, &item.CreatedAt, &item.DecidedAt,
		); err != nil {
			return res, err
		}
		res.Items = append(res.Items, item)
	}
	return res, rows.Err()
}

func (s *Store) DecideDueExtension(ctx context.Context, actor Actor, extID string, in DecideDueExtensionInput) (DueExtensionRequest, []Effect, error) {
	decision := strings.TrimSpace(in.Decision)
	if decision != "approve" && decision != "reject" {
		return DueExtensionRequest{}, nil, fmt.Errorf("%w: решение должно быть approve или reject", ErrInvalid)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DueExtensionRequest{}, nil, err
	}
	defer tx.Rollback(ctx)

	var item DueExtensionRequest
	var orgCode string
	err = tx.QueryRow(ctx, `
		SELECT r.id::text, r.task_id::text, r.document_id::text, d.title, COALESCE(d.reg_number, ''), s.kind,
		       r.requested_by, r.author_user_id, r.approver_user_id, r.old_due_at, r.proposed_due_at, r.approved_due_at,
		       r.reason, r.response_comment, r.status, r.created_at, r.decided_at, d.organization_code
		FROM due_extension_requests r
		JOIN documents d ON d.id = r.document_id
		JOIN step_tasks t ON t.id = r.task_id
		JOIN route_steps s ON s.id = t.step_id
		WHERE r.id = $1::uuid
	`, extID).Scan(
		&item.ID, &item.TaskID, &item.DocumentID, &item.DocumentTitle, &item.DocumentRegNumber, &item.StepKind,
		&item.RequestedBy, &item.AuthorUserID, &item.ApproverUserID, &item.OldDueAt, &item.ProposedDueAt, &item.ApprovedDueAt,
		&item.Reason, &item.ResponseComment, &item.Status, &item.CreatedAt, &item.DecidedAt, &orgCode,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return DueExtensionRequest{}, nil, ErrNotFound
	}
	if err != nil {
		return DueExtensionRequest{}, nil, err
	}
	approverID := item.ApproverUserID
	if approverID == "" {
		approverID = item.AuthorUserID
	}
	if orgCode != actor.OrganizationCode || (approverID != actor.UserID && item.AuthorUserID != actor.UserID && !actor.has("admin")) {
		return DueExtensionRequest{}, nil, ErrForbidden
	}
	if item.Status != "ожидает" {
		return DueExtensionRequest{}, nil, fmt.Errorf("%w: запрос на перенос срока уже рассмотрен", ErrConflict)
	}

	comment := strings.TrimSpace(in.Comment)
	var effects []Effect
	if decision == "approve" {
		approvedDue := item.ProposedDueAt
		if strings.TrimSpace(in.NewDueAt) != "" {
			approvedDue, err = parseDeadlineInput(in.NewDueAt)
			if err != nil {
				return DueExtensionRequest{}, nil, err
			}
		}
		if err := tx.QueryRow(ctx, `
			UPDATE due_extension_requests
			SET status = 'согласовано',
			    approved_due_at = $2,
			    response_comment = $3,
			    decided_at = now()
			WHERE id = $1::uuid
			RETURNING status, approved_due_at, response_comment, decided_at
		`, item.ID, approvedDue, comment).Scan(&item.Status, &item.ApprovedDueAt, &item.ResponseComment, &item.DecidedAt); err != nil {
			return DueExtensionRequest{}, nil, err
		}
		auditReason := firstNonEmpty(comment, item.Reason)
		if err := applyOfficialDue(ctx, tx, item.DocumentID, actor.UserID, approvedDue, auditReason); err != nil {
			return DueExtensionRequest{}, nil, err
		}
		effects = append(effects, Effect{
			Kind:       "notification",
			DocumentID: item.DocumentID,
			TaskID:     item.TaskID,
			AssigneeID: item.RequestedBy,
			Title:      "Перенос срока согласован: " + item.DocumentTitle,
			Due:        approvedDue,
		})
	} else {
		if err := tx.QueryRow(ctx, `
			UPDATE due_extension_requests
			SET status = 'отклонено',
			    response_comment = $2,
			    decided_at = now()
			WHERE id = $1::uuid
			RETURNING status, response_comment, decided_at
		`, item.ID, comment).Scan(&item.Status, &item.ResponseComment, &item.DecidedAt); err != nil {
			return DueExtensionRequest{}, nil, err
		}
		auditReason := firstNonEmpty(comment, "отказано в переносе срока")
		if err := writeAudit(ctx, tx, item.DocumentID, actor.UserID, "перенос_срока", formatDueForAudit(item.OldDueAt), "отклонено", auditReason); err != nil {
			return DueExtensionRequest{}, nil, err
		}
		effects = append(effects, Effect{
			Kind:       "notification",
			DocumentID: item.DocumentID,
			TaskID:     item.TaskID,
			AssigneeID: item.RequestedBy,
			Title:      "Отказ в переносе срока: " + item.DocumentTitle,
		})
	}

	if err := tx.Commit(ctx); err != nil {
		return DueExtensionRequest{}, nil, err
	}
	return item, effects, nil
}

func (s *Store) HideControlTasks(ctx context.Context, actor Actor, in HideControlTasksInput) (int, error) {
	if !in.HideAll && len(in.TaskIDs) == 0 {
		return 0, fmt.Errorf("%w: выберите задачи или укажите hide_all", ErrInvalid)
	}
	if in.HideAll {
		tag, err := s.pool.Exec(ctx, `
			INSERT INTO user_task_control_hidden (user_id, task_id)
			SELECT $1, t.id
			FROM step_tasks t
			JOIN documents d ON d.id = t.document_id
			JOIN route_steps s ON s.id = t.step_id
			WHERE d.organization_code = $2
			  AND t.assignee_user_id <> $1
			  AND t.state IN ('назначена', 'ожидает_подтверждения')
			  AND (
			    d.author_user_id = $1
			    OR d.addressee_user_id = $1
			    OR ($3::bool AND t.plan_due_at IS NOT NULL AND (d.is_confidential = false OR $4::bool))
			  )
			  AND NOT EXISTS (
			    SELECT 1 FROM route_steps prev
			    WHERE prev.route_id = s.route_id
			      AND prev.order_no < s.order_no
			      AND prev.is_blocking
			      AND NOT EXISTS (
			        SELECT 1 FROM step_tasks pt
			        WHERE pt.step_id = prev.id
			          AND pt.state IN ('согласовано', 'подписано', 'исполнено', 'ознакомлен', 'пропущен')
			      )
			  )
			ON CONFLICT (user_id, task_id) DO NOTHING
		`, actor.UserID, actor.OrganizationCode, actor.isController(), actor.has("admin"))
		if err != nil {
			return 0, err
		}
		return int(tag.RowsAffected()), nil
	}

	clean := make([]string, 0, len(in.TaskIDs))
	seen := map[string]bool{}
	for _, id := range in.TaskIDs {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			seen[id] = true
			clean = append(clean, id)
		}
	}
	if len(clean) == 0 {
		return 0, fmt.Errorf("%w: не переданы идентификаторы задач", ErrInvalid)
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO user_task_control_hidden (user_id, task_id)
		SELECT $1, t.id
		FROM step_tasks t
		JOIN documents d ON d.id = t.document_id
		WHERE d.organization_code = $2
		  AND t.id = ANY($3::uuid[])
		ON CONFLICT (user_id, task_id) DO NOTHING
	`, actor.UserID, actor.OrganizationCode, clean)
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

func isProtocolLocked(doc Document) bool {
	if doc.TypeCode != "протокол" {
		return false
	}
	if doc.ProtocolData != nil && strings.TrimSpace(strVal(doc.ProtocolData["locked_by_next_protocol_id"])) != "" {
		return true
	}
	return false
}

func checkProtocolEditable(doc Document) error {
	if isProtocolLocked(doc) {
		return fmt.Errorf("%w: %s", ErrConflict, ErrMsgProtocolLocked)
	}
	return nil
}

func lockParentProtocol(ctx context.Context, tx pgx.Tx, parentID, nextProtocolID, actorUserID string) error {
	if _, err := tx.Exec(ctx, `
		UPDATE documents
		SET protocol_data = COALESCE(protocol_data, '{}'::jsonb) || jsonb_build_object('locked_by_next_protocol_id', $2::text),
		    updated_at = now()
		WHERE id = $1::uuid
	`, parentID, nextProtocolID); err != nil {
		return err
	}
	return writeAudit(ctx, tx, parentID, actorUserID, "закрытие_протокола", "", nextProtocolID, ErrMsgProtocolLocked)
}

func (s *Store) canManageProtocolTasks(ctx context.Context, q querier, actor Actor, doc Document) (bool, error) {
	if doc.OrganizationCode != actor.OrganizationCode {
		return false, nil
	}
	if doc.AuthorUserID == actor.UserID ||
		actor.has("admin") ||
		actor.canEdit() ||
		actor.has("manager") ||
		actor.hasContour(doc.BusinessDomain, ContourLevelLead) {
		return true, nil
	}
	if strVal(doc.ProtocolData["chairperson_user_id"]) == actor.UserID {
		return true, nil
	}
	var isDirAssistant bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM document_directions
			WHERE (assistant_user_id = $1 OR director_user_id = $1)
			  AND ($2 = '' OR code = $2)
		)
	`, actor.UserID, doc.DirectionCode).Scan(&isDirAssistant)
	return isDirAssistant, err
}

func syncProtocolDataItemsOnAction(proto map[string]any, targetUsers map[string]bool, action, newDueDate string) {
	if proto == nil {
		return
	}
	for _, key := range []string{"items", "tasks"} {
		rawSlice, ok := proto[key].([]any)
		if !ok {
			continue
		}
		for _, elem := range rawSlice {
			row, ok := elem.(map[string]any)
			if !ok {
				continue
			}
			if uid := strVal(row["assignee_user_id"]); uid != "" && targetUsers[uid] {
				if action == "shift_due" && newDueDate != "" {
					row["due_date"] = newDueDate
					row["due_at"] = newDueDate
				}
				if action == "close_tasks" {
					row["done"] = true
					row["status"] = "исполнено"
				}
			}
			if assignees, ok := row["assignees"].([]any); ok {
				for _, aElem := range assignees {
					aMap, ok := aElem.(map[string]any)
					if !ok {
						continue
					}
					if uid := strVal(aMap["user_id"]); uid != "" && targetUsers[uid] {
						if action == "shift_due" && newDueDate != "" {
							aMap["due_date"] = newDueDate
							aMap["due_at"] = newDueDate
						}
						if action == "close_tasks" {
							aMap["done"] = true
							aMap["status"] = "исполнено"
						}
					}
				}
			}
		}
	}
}

func (s *Store) ProtocolActions(ctx context.Context, actor Actor, colleagues []Colleague, docID string, in ProtocolActionInput) (Document, []Effect, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Document{}, nil, err
	}
	defer tx.Rollback(ctx)

	doc, err := loadDocument(ctx, tx, docID, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return Document{}, nil, err
	}
	if doc.OrganizationCode != actor.OrganizationCode || doc.Status == "Закрыт (в деле)" {
		return Document{}, nil, ErrForbidden
	}
	if doc.TypeCode != "протокол" {
		return Document{}, nil, fmt.Errorf("%w: действие доступно только для протокола совещания", ErrInvalid)
	}
	if err := checkProtocolEditable(doc); err != nil {
		return Document{}, nil, err
	}
	allowed, err := s.canManageProtocolTasks(ctx, tx, actor, doc)
	if err != nil {
		return Document{}, nil, err
	}
	if !allowed {
		return Document{}, nil, ErrForbidden
	}

	var cleanUsers []string
	targetUsers := map[string]bool{}
	for _, uid := range in.AssigneeUserIDs {
		uid = strings.TrimSpace(uid)
		if uid != "" && !targetUsers[uid] {
			targetUsers[uid] = true
			cleanUsers = append(cleanUsers, uid)
		}
	}
	if len(cleanUsers) == 0 {
		return Document{}, nil, fmt.Errorf("%w: выберите хотя бы одного исполнителя", ErrInvalid)
	}

	proto := doc.ProtocolData
	if proto == nil {
		proto = map[string]any{}
	}
	var notes []any
	if existing, ok := proto["service_notes"].([]any); ok {
		notes = existing
	}

	reason := strings.TrimSpace(in.Reason)
	action := strings.TrimSpace(in.Action)
	var effects []Effect

	switch action {
	case "shift_due":
		if reason == "" {
			return Document{}, nil, fmt.Errorf("%w: укажите причину переноса срока", ErrInvalid)
		}
		if strings.TrimSpace(in.NewDueDate) == "" {
			return Document{}, nil, fmt.Errorf("%w: укажите новую дату исполнения", ErrInvalid)
		}
		newDue, err := parseDeadlineInput(in.NewDueDate)
		if err != nil {
			return Document{}, nil, err
		}
		dueStr := newDue.Format("2006-01-02")
		tag, err := tx.Exec(ctx, `
			UPDATE step_tasks
			SET plan_due_at = $3
			WHERE document_id = $1::uuid
			  AND assignee_user_id = ANY($2::text[])
			  AND state IN ('назначена', 'ожидает_подтверждения')
		`, doc.ID, cleanUsers, newDue)
		if err != nil {
			return Document{}, nil, err
		}
		syncProtocolDataItemsOnAction(proto, targetUsers, "shift_due", dueStr)
		notes = append(notes, map[string]any{
			"at":                time.Now().UTC().Format(time.RFC3339),
			"by_user_id":        actor.UserID,
			"action":            "shift_due",
			"assignee_user_ids": cleanUsers,
			"new_due_date":      dueStr,
			"affected_tasks":    tag.RowsAffected(),
			"reason":            reason,
		})
		proto["service_notes"] = notes
		protoBytes, err := json.Marshal(proto)
		if err != nil {
			return Document{}, nil, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE documents SET protocol_data = $2::jsonb, updated_at = now() WHERE id = $1::uuid
		`, doc.ID, protoBytes); err != nil {
			return Document{}, nil, err
		}
		auditDetail := fmt.Sprintf("%s (исполнители: %s)", reason, strings.Join(cleanUsers, ", "))
		if err := writeAudit(ctx, tx, doc.ID, actor.UserID, "перенос_срока", "", dueStr, auditDetail); err != nil {
			return Document{}, nil, err
		}
		for _, uid := range cleanUsers {
			effects = append(effects, Effect{
				Kind:       "notification",
				DocumentID: doc.ID,
				AssigneeID: uid,
				Title:      "Перенесён срок исполнения протокола: " + doc.Title,
				Due:        newDue,
			})
		}

	case "close_tasks":
		orderRows, err := tx.Query(ctx, `
			SELECT DISTINCT s.order_no
			FROM step_tasks t
			JOIN route_steps s ON s.id = t.step_id
			WHERE t.document_id = $1::uuid
			  AND t.assignee_user_id = ANY($2::text[])
			  AND t.state IN ('назначена', 'ожидает_подтверждения')
			ORDER BY s.order_no
		`, doc.ID, cleanUsers)
		if err != nil {
			return Document{}, nil, err
		}
		var touchedOrders []int
		for orderRows.Next() {
			var ord int
			if err := orderRows.Scan(&ord); err != nil {
				orderRows.Close()
				return Document{}, nil, err
			}
			touchedOrders = append(touchedOrders, ord)
		}
		orderRows.Close()

		tag, err := tx.Exec(ctx, `
			UPDATE step_tasks
			SET state = 'исполнено',
			    decided_at = now(),
			    comment = COALESCE(NULLIF($3, ''), comment)
			WHERE document_id = $1::uuid
			  AND assignee_user_id = ANY($2::text[])
			  AND state IN ('назначена', 'ожидает_подтверждения')
		`, doc.ID, cleanUsers, reason)
		if err != nil {
			return Document{}, nil, err
		}
		syncProtocolDataItemsOnAction(proto, targetUsers, "close_tasks", "")
		notes = append(notes, map[string]any{
			"at":                time.Now().UTC().Format(time.RFC3339),
			"by_user_id":        actor.UserID,
			"action":            "close_tasks",
			"assignee_user_ids": cleanUsers,
			"affected_tasks":    tag.RowsAffected(),
			"reason":            reason,
		})
		proto["service_notes"] = notes
		protoBytes, err := json.Marshal(proto)
		if err != nil {
			return Document{}, nil, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE documents SET protocol_data = $2::jsonb, updated_at = now() WHERE id = $1::uuid
		`, doc.ID, protoBytes); err != nil {
			return Document{}, nil, err
		}
		if doc.RouteInstanceID != nil && len(touchedOrders) > 0 {
			for _, ord := range touchedOrders {
				done, err := blockingGroupDone(ctx, tx, *doc.RouteInstanceID, ord)
				if err != nil {
					return Document{}, nil, err
				}
				if done {
					more, err := advance(ctx, tx, doc, colleagues, *doc.RouteInstanceID, ord)
					if err != nil {
						return Document{}, nil, err
					}
					effects = append(effects, more...)
				}
			}
		}
		auditDetail := firstNonEmpty(reason, "закрыто помощником/ответственным") + " (исполнители: " + strings.Join(cleanUsers, ", ") + ")"
		if err := writeAudit(ctx, tx, doc.ID, actor.UserID, "закрытие_задач_протокола", "назначена", "исполнено", auditDetail); err != nil {
			return Document{}, nil, err
		}

	default:
		return Document{}, nil, fmt.Errorf("%w: неизвестное действие протокола %s", ErrInvalid, in.Action)
	}

	if err := tx.Commit(ctx); err != nil {
		return Document{}, nil, err
	}
	updated, err := loadDocument(ctx, s.pool, doc.ID, actor.UserID, actor.DepartmentCode)
	return updated, effects, err
}
