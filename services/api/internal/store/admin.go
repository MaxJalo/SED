package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
)

var routeBasis = map[string]string{
	"входящий":          "Регистратор принимает документ, руководитель ставит резолюцию, дальше поручение или ознакомление. Так же регистрируется входящий межкорпоративный документ стороны Б.",
	"исходящий":         "Руководитель исполнителя, профильная проверка, подписант, затем канцелярия подтверждает отправку. Односторонний документ группы уходит этим маршрутом у стороны А.",
	"служебная_записка": "Профильная проверка, если она нужна, затем адресат решает: поручение, отказ или к сведению.",
	"приказ":            "Руководитель инициатора, заинтересованное подразделение, юрист, проверка реквизитов канцелярией, подписант, ознакомление и контроль исполнения.",
	"распоряжение":      "Тот же маршрут, что у приказа.",
	"поручение":         "Исполнитель сдаёт результат, автор принимает его подтверждением. Отдельный шаг приёмки не нужен.",
	"протокол":          "Председатель подписывает, участники знакомятся, поручения исполняются.",
	"заявка":            "Короткий внутренний маршрут: руководитель и исполнитель. В концепциях отдельного класса заявки нет.",
	"договор":           "Предметная, юридическая и финансовая проверки идут параллельно, затем проверка лимита и подписант своей стороны. Вторая сторона ведёт собственную карточку.",
	"допсоглашение":     "Тот же цикл, что у договора.",
	"лна":               "Владелец, параллельно профильное подразделение и юрист, затем кадровая проверка, утверждение и ознакомление.",
	"тз":                "Инициатор проекта, проектные роли, утверждение и приёмка результата. Конструкторский и технологический документ ведётся этим шаблоном, пока нет отдельного вида.",
	"ткп":               "Тот же маршрут, что у исходящего.",
	"счет":              "Проверка реквизитов и отражение в учёте.",
	"акт":               "Согласование, подписание своей стороны и исполнение. У контрагента своя карточка.",
	"график_запуска":    "Проверка РПО, согласование заинтересованных, инвестор только при финансировании, утверждение и ознакомление.",
	"распоряжение_о_начале": "Куратор, РПО, заказчик, инвестор при финансировании, утверждение, совещание и задача руководителю проекта. Регистрации в этом маршруте нет.",
	"приказ_о_начале":       "Проверка комплекта, проектные роли, инвестор и портфель по флагам, утверждение, регистрация и задача руководителю проекта.",
	"приказ_об_изменении":   "Анализ, комитет, проверка РПО, финансы только при изменении бюджета, роли, утверждение, регистрация и обновление плана.",
	"акт_проекта":           "Качество, производство, продажи и ПСД только по флагам акта, затем РПО, архив, финансы, роли и закрытие.",
	"бддс":                  "Затраты, ДДС, резерв по флагу, подпись инвестора и только затем главный бухгалтер.",
	"заключение_фс":         "Расчёт, виза начальника, подпись финансового директора, затем согласование куратора, заказчика и инвестора.",
}

type RouteSpawn struct {
	Target       string `json:"target"`
	AuthorUserID string `json:"author_user_id"`
}

type TypeAction struct {
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	Decision string `json:"decision"`
	Reason   bool   `json:"reason"`
	Primary  bool   `json:"primary"`
}

type RouteTemplateStep struct {
	ID               string       `json:"id"`
	OrderNo          int          `json:"order_no"`
	ParallelGroup    *int         `json:"parallel_group"`
	Kind             string       `json:"kind"`
	Caption          string       `json:"caption"`
	AssigneeRole     string       `json:"assignee_role"`
	AssigneeUserID   string       `json:"assignee_user_id,omitempty"`
	AssigneePosition string       `json:"assignee_position,omitempty"`
	DueDays          int          `json:"due_days"`
	Blocking         bool         `json:"blocking"`
	ConditionRule    string       `json:"condition_rule,omitempty"`
	IsMandatory      bool         `json:"is_mandatory"`
	IsOrderLocked    bool         `json:"is_order_locked"`
	IsStandardLocked bool         `json:"is_standard_locked,omitempty"`
	IsAffirmation    bool         `json:"is_affirmation,omitempty"`
	Spawns           []RouteSpawn `json:"spawns,omitempty"`
}

type RouteTemplate struct {
	ID        string              `json:"id"`
	TypeCode  string              `json:"type_code"`
	TypeName  string              `json:"type_name"`
	Basis     string              `json:"basis"`
	CreatedBy string              `json:"created_by,omitempty"`
	Steps     []RouteTemplateStep `json:"steps"`
}

type RoleGrant struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	Role      string `json:"role"`
	GrantedBy string `json:"granted_by"`
	CreatedAt string `json:"created_at"`
}

func MergeRoles(base, extra []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(base)+len(extra))
	for _, role := range append(append([]string{}, base...), extra...) {
		if role == "" || seen[role] {
			continue
		}
		seen[role] = true
		out = append(out, role)
	}
	return out
}

func (s *Store) GrantedRoles(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT role FROM role_grants WHERE user_id = $1 ORDER BY role`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var roles []string
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}

func (s *Store) GrantedRolesByUser(ctx context.Context) (map[string][]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT user_id, role FROM role_grants ORDER BY user_id, role`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var userID, role string
		if err := rows.Scan(&userID, &role); err != nil {
			return nil, err
		}
		out[userID] = append(out[userID], role)
	}
	return out, rows.Err()
}

func validateRoleGrant(role string) error {
	switch role {
	case "read", "write", "edit",
		"author", "clerk", "manager", "approver", "signer", "executor", "observer", "controller", "admin":
		return nil
	default:
		return fmt.Errorf("%w: недопустимая роль %s", ErrInvalid, role)
	}
}

func validatePermissionSet(perms []string) ([]string, error) {
	seen := map[string]bool{}
	var clean []string
	for _, p := range perms {
		if p == "" {
			continue
		}
		switch p {
		case "read", "write", "edit":
		default:
			return nil, fmt.Errorf("%w: в наборе прав только чтение, запись и изменение", ErrInvalid)
		}
		if !seen[p] {
			seen[p] = true
			clean = append(clean, p)
		}
	}
	return clean, nil
}

func (s *Store) ListRoleGrants(ctx context.Context, actor Actor) ([]RoleGrant, error) {
	if !actor.has("admin") {
		return nil, ErrForbidden
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, user_id, role, granted_by, to_char(created_at, 'YYYY-MM-DD HH24:MI')
		FROM role_grants
		WHERE organization_code = $1
		ORDER BY created_at DESC
	`, actor.OrganizationCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []RoleGrant{}
	for rows.Next() {
		var item RoleGrant
		if err := rows.Scan(&item.ID, &item.UserID, &item.Role, &item.GrantedBy, &item.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

func (s *Store) GrantRole(ctx context.Context, actor Actor, colleagues []Colleague, userID, role string) error {
	if !actor.has("admin") {
		return ErrForbidden
	}
	if err := validateRoleGrant(role); err != nil {
		return err
	}
	known := false
	for _, person := range colleagues {
		if person.UserID == userID && person.OrganizationCode == actor.OrganizationCode {
			known = true
			break
		}
	}
	if !known {
		return fmt.Errorf("%w: сотрудник не найден в юрлице", ErrInvalid)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		INSERT INTO role_grants (id, user_id, role, organization_code, granted_by)
		VALUES (gen_random_uuid(), $1, $2, $3, $4)
		ON CONFLICT (user_id, role, organization_code) DO NOTHING
	`, userID, role, actor.OrganizationCode, actor.UserID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (id, document_id, user_id, action, reason)
		VALUES (gen_random_uuid(), NULL, $1, 'права', $2)
	`, actor.UserID, "выдано право "+role+" сотруднику "+userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) SetUserPermissions(ctx context.Context, actor Actor, colleagues []Colleague, userID string, permissions []string) error {
	if !actor.has("admin") {
		return ErrForbidden
	}
	clean, err := validatePermissionSet(permissions)
	if err != nil {
		return err
	}
	known := false
	for _, person := range colleagues {
		if person.UserID == userID && person.OrganizationCode == actor.OrganizationCode {
			known = true
			break
		}
	}
	if !known {
		return fmt.Errorf("%w: сотрудник не найден в юрлице", ErrInvalid)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		DELETE FROM role_grants
		WHERE user_id = $1 AND organization_code = $2
		  AND role IN ('read', 'write', 'edit')
	`, userID, actor.OrganizationCode); err != nil {
		return err
	}
	for _, perm := range clean {
		if _, err := tx.Exec(ctx, `
			INSERT INTO role_grants (id, user_id, role, organization_code, granted_by)
			VALUES (gen_random_uuid(), $1, $2, $3, $4)
		`, userID, perm, actor.OrganizationCode, actor.UserID); err != nil {
			return err
		}
	}
	summary := "сняты все дополнительные права у " + userID
	if len(clean) > 0 {
		summary = fmt.Sprintf("установлены права %v для %s", clean, userID)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (id, document_id, user_id, action, reason)
		VALUES (gen_random_uuid(), NULL, $1, 'права', $2)
	`, actor.UserID, summary); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) RevokeRole(ctx context.Context, actor Actor, grantID string) (string, error) {
	if !actor.has("admin") {
		return "", ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	var userID, role string
	err = tx.QueryRow(ctx, `
		DELETE FROM role_grants
		WHERE id = $1::uuid AND organization_code = $2
		RETURNING user_id, role
	`, grantID, actor.OrganizationCode).Scan(&userID, &role)
	if err == pgx.ErrNoRows {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (id, document_id, user_id, action, reason)
		VALUES (gen_random_uuid(), NULL, $1, 'роль', $2)
	`, actor.UserID, "снята роль "+role+" у сотрудника "+userID); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return userID, nil
}

func (s *Store) ListRouteTemplates(ctx context.Context, actor Actor) ([]RouteTemplate, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id::text, t.code, t.name, COALESCE(r.created_by, ''),
		       s.id::text, s.order_no, s.parallel_group, s.kind, COALESCE(s.caption, ''), COALESCE(s.assignee_role, ''), COALESCE(s.assignee_user_id, ''), COALESCE(s.assignee_position, ''),
		       COALESCE(s.due_days, 2), s.is_blocking, COALESCE(s.condition_rule, ''),
		       s.is_mandatory, s.is_order_locked, COALESCE(s.is_standard_locked, false),
		       COALESCE(s.is_affirmation, false), COALESCE(s.spawns, '[]'::jsonb)
		FROM routes r
		JOIN document_types t ON t.id = r.type_id
		LEFT JOIN route_steps s ON s.route_id = r.id
		WHERE r.is_template = true AND r.status = 'действует'
		ORDER BY t.name, s.order_no, s.kind, s.id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[string]*RouteTemplate{}
	var order []string
	for rows.Next() {
		var id, code, name, createdBy string
		var stepID *string
		var orderNo *int
		var parallel *int
		var kind, caption, role, assigneeUser, assigneePosition, condition *string
		var due *int
		var blocking, mandatory, orderLocked, standardLocked, affirmation *bool
		var spawnsRaw []byte
		if err := rows.Scan(&id, &code, &name, &createdBy, &stepID, &orderNo, &parallel, &kind, &caption, &role, &assigneeUser, &assigneePosition, &due, &blocking, &condition, &mandatory, &orderLocked, &standardLocked, &affirmation, &spawnsRaw); err != nil {
			return nil, err
		}
		item := byID[id]
		if item == nil {
			item = &RouteTemplate{ID: id, TypeCode: code, TypeName: name, Basis: routeBasis[code], CreatedBy: createdBy, Steps: []RouteTemplateStep{}}
			byID[id] = item
			order = append(order, id)
		}
		if orderNo == nil || kind == nil {
			continue
		}
		step := RouteTemplateStep{OrderNo: *orderNo, ParallelGroup: parallel, Kind: *kind, DueDays: 2, Blocking: true}
		if stepID != nil {
			step.ID = *stepID
		}
		if mandatory != nil {
			step.IsMandatory = *mandatory
		}
		if orderLocked != nil {
			step.IsOrderLocked = *orderLocked
		}
		if standardLocked != nil {
			step.IsStandardLocked = *standardLocked
		}
		if affirmation != nil {
			step.IsAffirmation = *affirmation
		}
		if len(spawnsRaw) > 0 {
			_ = json.Unmarshal(spawnsRaw, &step.Spawns)
		}
		if caption != nil {
			step.Caption = *caption
		}
		if role != nil {
			step.AssigneeRole = *role
		}
		if assigneeUser != nil {
			step.AssigneeUserID = *assigneeUser
		}
		if assigneePosition != nil {
			step.AssigneePosition = *assigneePosition
		}
		if condition != nil {
			step.ConditionRule = *condition
		}
		if due != nil {
			step.DueDays = *due
		}
		if blocking != nil {
			step.Blocking = *blocking
		}
		item.Steps = append(item.Steps, step)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]RouteTemplate, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	return out, nil
}

func validateTemplateSteps(steps []RouteTemplateStep) error {
	if len(steps) == 0 {
		return fmt.Errorf("%w: маршрут не может быть пустым", ErrInvalid)
	}
	for _, step := range steps {
		switch step.Kind {
		case "approval", "signing", "execution", "acknowledgment", "resolution", "review", "registration":
		default:
			return fmt.Errorf("%w: недопустимый тип шага %s", ErrInvalid, step.Kind)
		}
		switch step.ConditionRule {
		case "", "customer_contract", "addressee_above", "skip_no_manager",
			"has_funding", "in_portfolio", "has_reserve", "budget_changed",
			"act_quality", "act_production", "act_sales", "act_psd":
		default:
			return fmt.Errorf("%w: неизвестное условие этапа %s", ErrInvalid, step.ConditionRule)
		}
		switch step.AssigneeRole {
		case "author", "clerk", "manager", "approver", "signer", "executor", "observer", "controller":
		default:
			return fmt.Errorf("%w: недопустимая роль шага %s", ErrInvalid, step.AssigneeRole)
		}
		if step.OrderNo <= 0 {
			return fmt.Errorf("%w: номер этапа должен быть больше нуля", ErrInvalid)
		}
		if step.DueDays < 0 || step.DueDays > 60 {
			return fmt.Errorf("%w: срок этапа от 0 до 60 рабочих дней", ErrInvalid)
		}
		if step.IsAffirmation && step.Kind != "signing" {
			return fmt.Errorf("%w: утверждение хранится как подписание", ErrInvalid)
		}
		cards := 0
		for _, spawn := range step.Spawns {
			if strings.TrimSpace(spawn.AuthorUserID) == "" || strings.TrimSpace(spawn.Target) == "" {
				return fmt.Errorf("%w: строка создаваемого документа сохраняется только вместе с сотрудником", ErrInvalid)
			}
			if spawn.Target == projectCardSpawn {
				cards++
			}
		}
		if cards > 1 {
			return fmt.Errorf("%w: у утверждения одна карточка проекта", ErrInvalid)
		}
	}
	return nil
}

func canSaveRouteTemplate(actor Actor, createdBy string) bool {
	if actor.has("clerk") || actor.has("admin") {
		return true
	}
	return actor.has("manager") && createdBy != "" && createdBy == actor.UserID
}

func validateTemplateLockedSteps(existing []RouteTemplateStep, next []RouteTemplateStep) error {
	_ = existing
	_ = next
	return nil
}

func (s *Store) SaveRouteTemplate(ctx context.Context, actor Actor, routeID string, steps []RouteTemplateStep) (RouteTemplate, error) {
	if !actor.has("clerk") && !actor.has("admin") && !actor.has("manager") {
		return RouteTemplate{}, ErrForbidden
	}
	if err := validateTemplateSteps(steps); err != nil {
		return RouteTemplate{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RouteTemplate{}, err
	}
	defer tx.Rollback(ctx)
	var code, createdBy string
	err = tx.QueryRow(ctx, `
		SELECT t.code, COALESCE(r.created_by, '')
		FROM routes r
		JOIN document_types t ON t.id = r.type_id
		WHERE r.id = $1::uuid AND r.is_template = true AND r.status = 'действует'
	`, routeID).Scan(&code, &createdBy)
	if err == pgx.ErrNoRows {
		return RouteTemplate{}, ErrNotFound
	}
	if err != nil {
		return RouteTemplate{}, err
	}
	if !canSaveRouteTemplate(actor, createdBy) {
		return RouteTemplate{}, fmt.Errorf("%w: менять чужой или системный шаблон может только канцелярия", ErrForbidden)
	}
	var existingSteps []RouteTemplateStep
	exRows, err := tx.Query(ctx, `
		SELECT id::text, order_no, kind, COALESCE(caption, ''), COALESCE(assignee_role, ''), is_mandatory, COALESCE(is_standard_locked, false)
		FROM route_steps WHERE route_id = $1::uuid ORDER BY order_no, kind
	`, routeID)
	if err != nil {
		return RouteTemplate{}, err
	}
	for exRows.Next() {
		var es RouteTemplateStep
		if err := exRows.Scan(&es.ID, &es.OrderNo, &es.Kind, &es.Caption, &es.AssigneeRole, &es.IsMandatory, &es.IsStandardLocked); err != nil {
			exRows.Close()
			return RouteTemplate{}, err
		}
		existingSteps = append(existingSteps, es)
	}
	exRows.Close()
	if err := exRows.Err(); err != nil {
		return RouteTemplate{}, err
	}
	if err := validateTemplateLockedSteps(existingSteps, steps); err != nil {
		return RouteTemplate{}, err
	}
	var used int
	if err := tx.QueryRow(ctx, `
		SELECT COUNT(*) FROM step_tasks st
		JOIN route_steps s ON s.id = st.step_id
		WHERE s.route_id = $1::uuid
	`, routeID).Scan(&used); err != nil {
		return RouteTemplate{}, err
	}
	if used > 0 {
		return RouteTemplate{}, fmt.Errorf("%w: по шаблону уже есть задачи", ErrConflict)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM route_steps WHERE route_id = $1::uuid`, routeID); err != nil {
		return RouteTemplate{}, err
	}
	for _, step := range steps {
		var parallel any
		if step.ParallelGroup != nil {
			parallel = *step.ParallelGroup
		}
		for _, spawn := range step.Spawns {
			if spawn.Target == projectCardSpawn {
				continue
			}
			var known bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM document_types WHERE code = $1)`, spawn.Target).Scan(&known); err != nil {
				return RouteTemplate{}, err
			}
			if !known {
				return RouteTemplate{}, fmt.Errorf("%w: неизвестный вид для создания %s", ErrInvalid, spawn.Target)
			}
		}
		rawSpawns, err := json.Marshal(step.Spawns)
		if err != nil {
			return RouteTemplate{}, err
		}
		if step.Spawns == nil {
			rawSpawns = []byte("[]")
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO route_steps (
				id, route_id, order_no, parallel_group, kind, caption, is_blocking, sla_enabled, due_days, condition_rule, assignee_role, assignee_user_id, assignee_position, is_mandatory, is_order_locked, is_standard_locked, is_affirmation, spawns
			) VALUES (
				gen_random_uuid(), $1::uuid, $2, $3, $4, $5, $6, $6, $7, $8, NULLIF($9, ''), NULLIF($10, ''), NULLIF($11, ''), $12, $13, $14, $15, $16::jsonb
			)
		`, routeID, step.OrderNo, parallel, step.Kind, step.Caption, step.Blocking, step.DueDays, step.ConditionRule, step.AssigneeRole, step.AssigneeUserID, step.AssigneePosition, step.IsMandatory, step.IsOrderLocked, step.IsStandardLocked, step.IsAffirmation, rawSpawns); err != nil {
			return RouteTemplate{}, err
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (id, document_id, user_id, action, reason)
		VALUES (gen_random_uuid(), NULL, $1, 'маршрут', $2)
	`, actor.UserID, "изменён шаблон маршрута "+code); err != nil {
		return RouteTemplate{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RouteTemplate{}, err
	}
	items, err := s.ListRouteTemplates(ctx, actor)
	if err != nil {
		return RouteTemplate{}, err
	}
	for _, item := range items {
		if item.ID == routeID {
			return item, nil
		}
	}
	return RouteTemplate{}, ErrNotFound
}

func processTypeCode(name string) (string, error) {
	raw := strings.TrimSpace(name)
	if raw == "" {
		return "", fmt.Errorf("%w: укажите название типа", ErrInvalid)
	}
	if len([]rune(raw)) > 80 {
		return "", fmt.Errorf("%w: название длиннее 80 знаков", ErrInvalid)
	}
	var slug strings.Builder
	dash := false
	for _, r := range strings.ToLower(raw) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			slug.WriteRune(r)
			dash = false
			continue
		}
		if !dash && slug.Len() > 0 {
			slug.WriteByte('_')
			dash = true
		}
	}
	code := strings.Trim(slug.String(), "_")
	if code == "" {
		return "", fmt.Errorf("%w: название должно содержать буквы", ErrInvalid)
	}
	code = "процесс_" + code
	if len([]rune(code)) > 80 {
		code = strings.Trim(string([]rune(code)[:80]), "_")
	}
	return code, nil
}

func (s *Store) CreateRouteProcess(ctx context.Context, actor Actor, name string) (RouteTemplate, error) {
	if !actor.has("clerk") && !actor.has("admin") && !actor.has("manager") {
		return RouteTemplate{}, ErrForbidden
	}
	title := strings.TrimSpace(name)
	base, err := processTypeCode(title)
	if err != nil {
		return RouteTemplate{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RouteTemplate{}, err
	}
	defer tx.Rollback(ctx)
	var taken bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM document_types WHERE lower(name) = lower($1))`, title).Scan(&taken); err != nil {
		return RouteTemplate{}, err
	}
	if taken {
		return RouteTemplate{}, fmt.Errorf("%w: тип с таким названием уже есть", ErrInvalid)
	}
	var typeID string
	var code string
	for n := 0; n < 20; n++ {
		code = base
		if n > 0 {
			code = fmt.Sprintf("%s_%d", base, n+1)
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO document_types (id, code, name, stream_kind)
			VALUES (gen_random_uuid(), $1, $2, 'внутренний')
			ON CONFLICT (code) DO NOTHING
			RETURNING id::text
		`, code, title).Scan(&typeID)
		if err == pgx.ErrNoRows {
			continue
		}
		if err != nil {
			return RouteTemplate{}, err
		}
		break
	}
	if typeID == "" {
		return RouteTemplate{}, fmt.Errorf("%w: не удалось подобрать код типа", ErrInvalid)
	}
	var routeID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO routes (id, type_id, document_id, template_id, is_template, status, created_by)
		VALUES (gen_random_uuid(), $1::uuid, NULL, NULL, true, 'действует', $2)
		RETURNING id::text
	`, typeID, actor.UserID).Scan(&routeID); err != nil {
		return RouteTemplate{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (id, document_id, user_id, action, reason)
		VALUES (gen_random_uuid(), NULL, $1, 'тип', $2)
	`, actor.UserID, "создан тип процесса "+title); err != nil {
		return RouteTemplate{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RouteTemplate{}, err
	}
	items, err := s.ListRouteTemplates(ctx, actor)
	if err != nil {
		return RouteTemplate{}, err
	}
	for _, item := range items {
		if item.ID == routeID {
			return item, nil
		}
	}
	return RouteTemplate{}, ErrNotFound
}

func isCustomProcess(code string) bool {
	return strings.HasPrefix(code, "процесс_")
}

func validateTypeActions(actions []TypeAction) error {
	if len(actions) > 12 {
		return fmt.Errorf("%w: не больше 12 кнопок", ErrInvalid)
	}
	for _, action := range actions {
		action.Label = strings.TrimSpace(action.Label)
		if action.Label == "" || len([]rune(action.Label)) > 40 {
			return fmt.Errorf("%w: у кнопки нужна подпись до 40 знаков", ErrInvalid)
		}
		if _, err := decisionState(action.Kind, Decision{Decision: action.Decision, Reason: "причина", RecommendationText: "текст"}); err != nil {
			return fmt.Errorf("%w: кнопка «%s» не подходит этому шагу", ErrInvalid, action.Label)
		}
	}
	return nil
}

func (s *Store) SaveTypeActions(ctx context.Context, actor Actor, routeID string, actions []TypeAction) error {
	if actions == nil {
		actions = []TypeAction{}
	}
	if err := validateTypeActions(actions); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var typeID, code, createdBy string
	err = tx.QueryRow(ctx, `
		SELECT t.id::text, t.code, COALESCE(r.created_by, '')
		FROM routes r
		JOIN document_types t ON t.id = r.type_id
		WHERE r.id = $1::uuid AND r.is_template = true AND r.status = 'действует'
	`, routeID).Scan(&typeID, &code, &createdBy)
	if err == pgx.ErrNoRows {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !actor.has("clerk") && !actor.has("admin") && !(isCustomProcess(code) && canSaveRouteTemplate(actor, createdBy)) {
		return ErrForbidden
	}
	raw, err := json.Marshal(actions)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE document_types SET actions = $2::jsonb WHERE id = $1::uuid`, typeID, raw); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (id, document_id, user_id, action, reason)
		VALUES (gen_random_uuid(), NULL, $1, 'тип', $2)
	`, actor.UserID, "кнопки типа "+code); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) customProcess(ctx context.Context, tx pgx.Tx, actor Actor, routeID string) (typeID, code, createdBy string, err error) {
	err = tx.QueryRow(ctx, `
		SELECT t.id::text, t.code, COALESCE(r.created_by, '')
		FROM routes r
		JOIN document_types t ON t.id = r.type_id
		WHERE r.id = $1::uuid AND r.is_template = true AND r.status = 'действует'
	`, routeID).Scan(&typeID, &code, &createdBy)
	if err == pgx.ErrNoRows {
		return "", "", "", ErrNotFound
	}
	if err != nil {
		return "", "", "", err
	}
	if !isCustomProcess(code) {
		return "", "", "", fmt.Errorf("%w: системный вид не изменяется", ErrForbidden)
	}
	if !canSaveRouteTemplate(actor, createdBy) {
		return "", "", "", fmt.Errorf("%w: менять чужой тип может только канцелярия", ErrForbidden)
	}
	return typeID, code, createdBy, nil
}

func (s *Store) RenameRouteProcess(ctx context.Context, actor Actor, routeID, name string) (RouteTemplate, error) {
	if !actor.has("clerk") && !actor.has("admin") && !actor.has("manager") {
		return RouteTemplate{}, ErrForbidden
	}
	title := strings.TrimSpace(name)
	if _, err := processTypeCode(title); err != nil {
		return RouteTemplate{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RouteTemplate{}, err
	}
	defer tx.Rollback(ctx)
	typeID, _, _, err := s.customProcess(ctx, tx, actor, routeID)
	if err != nil {
		return RouteTemplate{}, err
	}
	var taken bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM document_types WHERE lower(name) = lower($1) AND id <> $2::uuid)
	`, title, typeID).Scan(&taken); err != nil {
		return RouteTemplate{}, err
	}
	if taken {
		return RouteTemplate{}, fmt.Errorf("%w: тип с таким названием уже есть", ErrInvalid)
	}
	if _, err := tx.Exec(ctx, `UPDATE document_types SET name = $2 WHERE id = $1::uuid`, typeID, title); err != nil {
		return RouteTemplate{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (id, document_id, user_id, action, reason)
		VALUES (gen_random_uuid(), NULL, $1, 'тип', $2)
	`, actor.UserID, "переименован тип процесса в "+title); err != nil {
		return RouteTemplate{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RouteTemplate{}, err
	}
	items, err := s.ListRouteTemplates(ctx, actor)
	if err != nil {
		return RouteTemplate{}, err
	}
	for _, item := range items {
		if item.ID == routeID {
			return item, nil
		}
	}
	return RouteTemplate{}, ErrNotFound
}

func (s *Store) DeleteRouteProcess(ctx context.Context, actor Actor, routeID string) error {
	if !actor.has("clerk") && !actor.has("admin") && !actor.has("manager") {
		return ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	typeID, code, _, err := s.customProcess(ctx, tx, actor, routeID)
	if err != nil {
		return err
	}
	var docs int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM documents WHERE type_id = $1::uuid`, typeID).Scan(&docs); err != nil {
		return err
	}
	if docs > 0 {
		return fmt.Errorf("%w: по этому типу уже есть документы", ErrConflict)
	}
	var live int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM routes WHERE type_id = $1::uuid AND is_template = false`, typeID).Scan(&live); err != nil {
		return err
	}
	if live > 0 {
		return fmt.Errorf("%w: по этому типу уже есть маршруты", ErrConflict)
	}
	var linked int
	if err := tx.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM document_subtypes WHERE type_code = $1) +
			(SELECT COUNT(*) FROM document_templates WHERE type_code = $1)
	`, code).Scan(&linked); err != nil {
		return err
	}
	if linked > 0 {
		return fmt.Errorf("%w: у типа есть подвиды или бланки", ErrConflict)
	}
	var spawned bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM route_steps
			WHERE COALESCE(spawns, '[]'::jsonb) @> jsonb_build_array(jsonb_build_object('target', $1::text))
		)
	`, code).Scan(&spawned); err != nil {
		return err
	}
	if spawned {
		return fmt.Errorf("%w: тип указан в создании документов другого маршрута", ErrConflict)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM route_steps WHERE route_id = $1::uuid`, routeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM routes WHERE id = $1::uuid`, routeID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM document_types WHERE id = $1::uuid AND code = $2`, typeID, code); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (id, document_id, user_id, action, reason)
		VALUES (gen_random_uuid(), NULL, $1, 'тип', $2)
	`, actor.UserID, "удалён тип процесса "+code); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
