package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Actor struct {
	UserID           string
	OrganizationCode string
	DepartmentCode   string
	DepartmentName   string
	Roles            []string
	ContourLevels    map[string]string
	ContourTypeCodes map[string][]string
}

func (a Actor) has(role string) bool {
	for _, item := range a.Roles {
		if item == role {
			return true
		}
	}
	return false
}

func (a Actor) canWrite() bool {
	return a.has("write") || a.has("edit")
}

func (a Actor) canEdit() bool {
	return a.has("edit") || a.has("clerk") || a.has("admin")
}

func (a Actor) isWorker() bool {
	return a.canWrite() || a.has("author") || a.has("clerk") || a.has("manager") ||
		a.has("executor") || a.has("approver") || a.has("signer") ||
		a.has("controller") || a.has("admin")
}

func (a Actor) CanCreateType(typeCode string) bool {
	if a.has("admin") {
		return true
	}
	if IsProjectType(typeCode) {
		return true
	}
	if IsHRRequestType(typeCode) {
		return a.isWorker() || a.hasAnyContour(ContourLevelLead) || a.has("admin")
	}
	if IsHRType(typeCode) {
		return a.has("admin") || a.hasContourForType(HRContourDomain, ContourLevelLead, typeCode)
	}
	hasLead := a.hasAnyContour(ContourLevelLead)
	if !a.isWorker() && !hasLead {
		return false
	}
	if strings.HasPrefix(typeCode, "процесс_") {
		return true
	}
	switch typeCode {
	case "служебная_записка", "заявка", "исходящий", "договор",
		"допсоглашение", "лна", "тз", "ткп", "счет", "акт",
		"график_запуска", "распоряжение_о_начале", "приказ_о_начале", "приказ_об_изменении",
		"акт_проекта", "бддс", "заключение_фс":
		return true
	case "поручение":
		return a.has("manager") || a.has("clerk") || a.has("admin")
	case "входящий", "приказ", "распоряжение", "протокол":
		return a.canWrite() || a.has("clerk") || a.has("manager") || hasLead
	default:
		return false
	}
}

func (a Actor) CanCreateInDomain(typeCode, domain string) bool {
	if IsProjectType(typeCode) {
		return domain == ProjectContourDomain
	}
	if IsHRType(typeCode) && domain != HRContourDomain {
		return false
	}
	if !a.CanCreateType(typeCode) {
		return false
	}
	if IsHRRequestType(typeCode) {
		return domain == HRContourDomain
	}
	if domain == HRContourDomain {
		return a.has("admin") || a.hasContourForType(HRContourDomain, ContourLevelLead, typeCode)
	}
	if a.canWrite() || a.has("clerk") || a.has("manager") || a.has("admin") {
		return true
	}
	if domain == "общий" {
		return a.isWorker() || a.hasContour(domain, ContourLevelLead)
	}
	return a.hasContour(domain, ContourLevelLead)
}

func (a Actor) canRegister() bool { return a.canEdit() }

func (a Actor) canReadOrg() bool {
	return a.has("read") || a.has("edit") || a.has("clerk") || a.has("admin") || a.has("controller") || a.has("manager")
}

func (a Actor) isController() bool { return a.has("controller") }

func (a Actor) canPause() bool { return a.canEdit() || a.has("admin") }

type TypeInfo struct {
	Code            string       `json:"code"`
	Name            string       `json:"name"`
	StreamKind      string       `json:"stream_kind"`
	CanCreate       bool         `json:"can_create"`
	RequiredFields  []string     `json:"required_fields"`
	Actions         []TypeAction `json:"actions"`
	PrintFormStatus string       `json:"print_form_status"`
	PrintFormName   string       `json:"print_form_name"`
	PrintFormSource string       `json:"print_form_source"`
	PrintFormNote   string       `json:"print_form_note"`
	PrintFormLayout string       `json:"print_form_layout,omitempty"`
}

func RequiredFieldsFor(typeCode string) []string {
	switch typeCode {
	case "заявление_отпуск", "заявление_отгул_выходной", "заявление_отгул_без_сохранения":
		return []string{"title", "period_start", "period_end"}
	case "заявление_увольнение":
		return []string{"title", "period_start", "body"}
	case "заявление_иное":
		return []string{"title", "body"}
	case "заявление_расчетный_листок", "заявление_банк":
		return []string{"title"}
	}
	if IsHRPersonalDoc(typeCode) {
		return []string{"title", "addressee_user_id"}
	}
	if IsHRDeptReport(typeCode) {
		return []string{"title", "addressee_department_code"}
	}
	if IsHRType(typeCode) {
		return []string{"title", "body"}
	}
	switch typeCode {
	case "служебная_записка":
		return []string{"title", "body", "addressee_user_id"}
	case "заявка":
		return []string{"title", "body", "service_name"}
	case "входящий":
		return []string{"title", "counterparty_name", "addressee_user_id"}
	case "исходящий", "договор", "допсоглашение", "ткп", "счет", "акт":
		return []string{"title", "body", "counterparty_name"}
	default:
		return []string{"title", "body"}
	}
}

func (s *Store) Types(ctx context.Context, actor Actor) ([]TypeInfo, error) {
	rows, err := s.pool.Query(ctx, `SELECT code, name, stream_kind, COALESCE(actions, '[]'::jsonb) FROM document_types ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TypeInfo
	for rows.Next() {
		var item TypeInfo
		var raw []byte
		if err := rows.Scan(&item.Code, &item.Name, &item.StreamKind, &raw); err != nil {
			return nil, err
		}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &item.Actions); err != nil {
				return nil, err
			}
		}
		if item.Actions == nil {
			item.Actions = []TypeAction{}
		}
		item.CanCreate = actor.CanCreateType(item.Code)
		item.RequiredFields = RequiredFieldsFor(item.Code)
		form := PrintFormFor(item.Code)
		item.PrintFormStatus = form.Status
		item.PrintFormName = form.Name
		item.PrintFormSource = form.Source
		item.PrintFormNote = form.Note
		item.PrintFormLayout = form.layout
		out = append(out, item)
	}
	return out, rows.Err()
}

type SourceLinkInput struct {
	FromDocumentID string `json:"from_document_id"`
	LinkType       string `json:"link_type"`
}

type CreateInput struct {
	TypeCode            string            `json:"type_code"`
	SubtypeCode         string            `json:"subtype_code"`
	BusinessDomain      string            `json:"business_domain"`
	Title               string            `json:"title"`
	Body                string            `json:"body"`
	Importance          string            `json:"importance"`
	CustomerContract    bool              `json:"customer_contract"`
	DirectionCode       string            `json:"direction_code"`
	IsConfidential      bool              `json:"is_confidential"`
	ExternalNumber      string            `json:"external_number"`
	ExternalDate        string            `json:"external_date"`
	DeliveryChannel     string            `json:"delivery_channel"`
	IsClaim             bool              `json:"is_claim"`
	TopicText           string            `json:"topic_text"`
	InstructedByUserID  string            `json:"instructed_by_user_id"`
	ValidUntil          string            `json:"valid_until"`
	ProtocolData        map[string]any    `json:"protocol_data,omitempty"`
	AddresseeUserID     string            `json:"addressee_user_id"`
	AddresseeDepartment string            `json:"addressee_department_code"`
	CounterpartyName    string            `json:"counterparty_name"`
	CounterpartyINN     string            `json:"counterparty_inn"`
	ServiceName         string            `json:"service_name"`
	DueDate             string            `json:"due_date"`
	ControlDueDate      string            `json:"control_due_date"`
	PeriodStart         string            `json:"period_start"`
	PeriodEnd           string            `json:"period_end"`
	Amount              *float64          `json:"amount"`
	TargetDepartments   []string          `json:"target_departments,omitempty"`
	SourceLink          *SourceLinkInput  `json:"source_link,omitempty"`
	SourceLinks         []SourceLinkInput `json:"source_links,omitempty"`
}

func collectSourceLinks(in CreateInput) []SourceLinkInput {
	var links []SourceLinkInput
	seen := make(map[string]struct{})
	add := func(l SourceLinkInput) {
		l.FromDocumentID = strings.TrimSpace(l.FromDocumentID)
		l.LinkType = strings.TrimSpace(l.LinkType)
		if l.FromDocumentID == "" {
			return
		}
		key := l.FromDocumentID + "|" + l.LinkType
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		links = append(links, l)
	}
	for _, l := range in.SourceLinks {
		add(l)
	}
	if in.SourceLink != nil {
		add(*in.SourceLink)
	}
	return links
}

func validateRequiredFields(in CreateInput) error {
	if strings.TrimSpace(in.Title) == "" || in.TypeCode == "" {
		return fmt.Errorf("%w: укажите вид и заголовок документа", ErrInvalid)
	}
	for _, f := range RequiredFieldsFor(in.TypeCode) {
		switch f {
		case "body":
			if strings.TrimSpace(in.Body) == "" {
				return fmt.Errorf("%w: заполните содержание документа", ErrInvalid)
			}
		case "addressee_user_id":
			if strings.TrimSpace(in.AddresseeUserID) == "" {
				return fmt.Errorf("%w: выберите адресата документа", ErrInvalid)
			}
		case "counterparty_name":
			if strings.TrimSpace(in.CounterpartyName) == "" {
				return fmt.Errorf("%w: укажите контрагента", ErrInvalid)
			}
		case "service_name":
			if strings.TrimSpace(in.ServiceName) == "" {
				return fmt.Errorf("%w: укажите службу-адресат", ErrInvalid)
			}
		case "period_start":
			if strings.TrimSpace(in.PeriodStart) == "" {
				return fmt.Errorf("%w: укажите дату начала", ErrInvalid)
			}
		case "period_end":
			if strings.TrimSpace(in.PeriodEnd) == "" {
				return fmt.Errorf("%w: укажите дату окончания", ErrInvalid)
			}
		}
	}
	if in.TypeCode == "поручение" && strings.TrimSpace(in.AddresseeDepartment) == "" && strings.TrimSpace(in.AddresseeUserID) == "" {
		return fmt.Errorf("%w: выберите отдел для поручения", ErrInvalid)
	}
	return nil
}

func validateFormatFields(inn string, amount *float64) error {
	inn = strings.TrimSpace(inn)
	if inn != "" {
		if len(inn) != 10 && len(inn) != 12 {
			return fmt.Errorf("%w: ИНН должен содержать 10 или 12 цифр", ErrInvalid)
		}
		for i := 0; i < len(inn); i++ {
			if inn[i] < '0' || inn[i] > '9' {
				return fmt.Errorf("%w: ИНН должен содержать только цифры", ErrInvalid)
			}
		}
	}
	if amount != nil && *amount <= 0 {
		return fmt.Errorf("%w: сумма должна быть больше нуля", ErrInvalid)
	}
	return nil
}

func (s *Store) CreateDocument(ctx context.Context, actor Actor, idemKey, bodyHash string, in CreateInput, colleagues []Colleague) ([]byte, int, error) {
	if !actor.CanCreateType(in.TypeCode) {
		return nil, 0, fmt.Errorf("%w: ваша должность не может создавать документы вида %s", ErrForbidden, in.TypeCode)
	}
	if IsHRRequestType(in.TypeCode) {
		isHRAdmin := actor.has("admin") || actor.hasContourForType(HRContourDomain, ContourLevelLead, in.TypeCode)
		if reqAddr := strings.TrimSpace(in.AddresseeUserID); reqAddr != "" && reqAddr != actor.UserID && !isHRAdmin {
			return nil, 0, fmt.Errorf("%w: сотрудник может создавать заявление только от своего имени", ErrForbidden)
		}
		if strings.TrimSpace(in.AddresseeUserID) == "" {
			in.AddresseeUserID = actor.UserID
		}
		if strings.TrimSpace(in.AddresseeDepartment) == "" && in.AddresseeUserID == actor.UserID {
			in.AddresseeDepartment = actor.DepartmentCode
		}
	}
	if in.TypeCode == "поручение" && !actor.has("admin") && !actor.has("clerk") {
		if targetUser := strings.TrimSpace(in.AddresseeUserID); targetUser != "" {
			if !personInManagerScope(colleagues, actor, targetUser) {
				return nil, 0, fmt.Errorf("%w: поручение можно ставить только подчинённым сотрудникам", ErrForbidden)
			}
		} else if targetDept := strings.TrimSpace(in.AddresseeDepartment); targetDept != "" {
			if !departmentIsUnder(colleagues, targetDept, actor.DepartmentCode) {
				return nil, 0, fmt.Errorf("%w: поручение можно ставить только своему или подчинённому подразделению", ErrForbidden)
			}
		}
	}
	if err := validateRequiredFields(in); err != nil {
		return nil, 0, err
	}
	if err := validateFormatFields(in.CounterpartyINN, in.Amount); err != nil {
		return nil, 0, err
	}
	if in.Importance == "" {
		in.Importance = "обычная"
	}
	switch in.Importance {
	case "обычная", "повышенная", "немедленная":
	default:
		return nil, 0, fmt.Errorf("%w: неизвестная важность", ErrInvalid)
	}
	var parsedDue *time.Time
	if strings.TrimSpace(in.DueDate) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(in.DueDate))
		if err != nil {
			return nil, 0, fmt.Errorf("%w: срок должен быть в формате ГГГГ-ММ-ДД", ErrInvalid)
		}
		parsedDue = &t
	}
	var parsedPeriodStart, parsedPeriodEnd *time.Time
	if strings.TrimSpace(in.PeriodStart) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(in.PeriodStart))
		if err != nil {
			return nil, 0, fmt.Errorf("%w: дата начала должна быть в формате ГГГГ-ММ-ДД", ErrInvalid)
		}
		parsedPeriodStart = &t
	}
	if strings.TrimSpace(in.PeriodEnd) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(in.PeriodEnd))
		if err != nil {
			return nil, 0, fmt.Errorf("%w: дата окончания должна быть в формате ГГГГ-ММ-ДД", ErrInvalid)
		}
		parsedPeriodEnd = &t
	}
	if err := validateControlDue(in.ControlDueDate, strings.TrimSpace(in.DueDate)); err != nil {
		return nil, 0, err
	}
	if parsedPeriodStart != nil && parsedPeriodEnd != nil && parsedPeriodEnd.Before(*parsedPeriodStart) {
		return nil, 0, fmt.Errorf("%w: дата окончания не может быть раньше даты начала", ErrInvalid)
	}
	var parsedExternalDate, parsedValidUntil *time.Time
	if strings.TrimSpace(in.ExternalDate) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(in.ExternalDate))
		if err != nil {
			return nil, 0, fmt.Errorf("%w: дата внешнего документа должна быть в формате ГГГГ-ММ-ДД", ErrInvalid)
		}
		parsedExternalDate = &t
	}
	if strings.TrimSpace(in.ValidUntil) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(in.ValidUntil))
		if err != nil {
			return nil, 0, fmt.Errorf("%w: срок действия договора должен быть в формате ГГГГ-ММ-ДД", ErrInvalid)
		}
		parsedValidUntil = &t
	}
	instructedBy := strings.TrimSpace(in.InstructedByUserID)
	if instructedBy == "" && (in.TypeCode == "приказ" || in.TypeCode == "распоряжение") && (actor.has("manager") || actor.has("signer")) {
		instructedBy = actor.UserID
	}
	protoBytes := []byte(`{}`)
	if len(in.ProtocolData) > 0 {
		b, err := json.Marshal(in.ProtocolData)
		if err != nil {
			return nil, 0, fmt.Errorf("%w: некорректные данные протокола", ErrInvalid)
		}
		protoBytes = b
	}
	if strings.TrimSpace(in.SubtypeCode) == "" && !IsHRType(in.TypeCode) && !IsProjectType(in.TypeCode) {
		earlyDomain := strings.TrimSpace(in.BusinessDomain)
		if earlyDomain == "" {
			earlyDomain = "общий"
		}
		if !actor.CanCreateInDomain(in.TypeCode, earlyDomain) {
			return nil, 0, fmt.Errorf("%w: нет права ведения в контуре %s", ErrForbidden, earlyDomain)
		}
	}
	if body, code, ok, err := s.loadIdempotency(ctx, actor.UserID, idemKey, bodyHash); err != nil || ok {
		return body, code, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(ctx)

	var typeID string
	err = tx.QueryRow(ctx, `SELECT id::text FROM document_types WHERE code = $1`, in.TypeCode).Scan(&typeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, fmt.Errorf("%w: неизвестный вид документа", ErrInvalid)
	}
	if err != nil {
		return nil, 0, err
	}

	domain := strings.TrimSpace(in.BusinessDomain)
	if in.SubtypeCode != "" {
		var subTypeCode, subDomain string
		err = tx.QueryRow(ctx, `SELECT type_code, business_domain FROM document_subtypes WHERE code = $1`, in.SubtypeCode).Scan(&subTypeCode, &subDomain)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, fmt.Errorf("%w: неизвестный подвид документа", ErrInvalid)
		}
		if err != nil {
			return nil, 0, err
		}
		if subTypeCode != in.TypeCode {
			return nil, 0, fmt.Errorf("%w: подвид %s не относится к виду %s", ErrInvalid, in.SubtypeCode, in.TypeCode)
		}
		if domain == "" {
			domain = subDomain
		}
	}
	if IsHRType(in.TypeCode) {
		domain = HRContourDomain
	}
	if IsProjectType(in.TypeCode) {
		domain = ProjectContourDomain
	}
	if domain == "" {
		domain = "общий"
	}
	if !actor.CanCreateInDomain(in.TypeCode, domain) {
		return nil, 0, fmt.Errorf("%w: нет права ведения в контуре %s", ErrForbidden, domain)
	}

	directionCode := strings.TrimSpace(in.DirectionCode)
	if directionCode != "" {
		if _, err := loadDirection(ctx, tx, directionCode); errors.Is(err, ErrNotFound) {
			return nil, 0, fmt.Errorf("%w: неизвестное направление %s", ErrInvalid, directionCode)
		} else if err != nil {
			return nil, 0, err
		}
	}

	var orgSnap *OrganizationProfile
	var snapBytes []byte
	if domain == HRContourDomain {
		p, err := loadOrganizationProfile(ctx, tx, actor.OrganizationCode)
		if err != nil {
			return nil, 0, err
		}
		orgSnap = &p
		snapBytes, _ = json.Marshal(p)
	}
	targetDepts := in.TargetDepartments
	if targetDepts == nil {
		targetDepts = []string{}
	}

	var docID string
	err = tx.QueryRow(ctx, `
		INSERT INTO documents (
			id, type_id, subtype_code, business_domain, organization_code, status, importance, title, body,
			addressee_user_id, addressee_department_code, counterparty_name, counterparty_inn, service_name,
			due_date, period_start, period_end, amount, author_user_id, customer_contract, org_snapshot, target_departments,
			direction_code, is_confidential, external_number, external_date, delivery_channel, is_claim,
			topic_text, instructed_by_user_id, valid_until, protocol_data
		) VALUES (
			gen_random_uuid(), $1::uuid, $2, $3, $4, 'Черновик', $5, $6, $7,
			$8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20,
			$21, $22, $23, $24, $25, $26, $27, $28, $29, $30::jsonb
		) RETURNING id::text
	`, typeID, strings.TrimSpace(in.SubtypeCode), domain, actor.OrganizationCode, in.Importance, strings.TrimSpace(in.Title), strings.TrimSpace(in.Body),
		strings.TrimSpace(in.AddresseeUserID), strings.TrimSpace(in.AddresseeDepartment), strings.TrimSpace(in.CounterpartyName), strings.TrimSpace(in.CounterpartyINN),
		strings.TrimSpace(in.ServiceName), parsedDue, parsedPeriodStart, parsedPeriodEnd, in.Amount, actor.UserID, in.CustomerContract, nullableJSONB(snapBytes), targetDepts,
		directionCode, in.IsConfidential, strings.TrimSpace(in.ExternalNumber), parsedExternalDate, strings.TrimSpace(in.DeliveryChannel), in.IsClaim,
		strings.TrimSpace(in.TopicText), instructedBy, parsedValidUntil, protoBytes).Scan(&docID)
	if err != nil {
		return nil, 0, err
	}
	if strings.TrimSpace(in.ControlDueDate) != "" {
		dueText := ""
		if parsedDue != nil {
			dueText = parsedDue.Format("2006-01-02")
		}
		stub := Document{ID: docID, AuthorUserID: actor.UserID}
		if dueText != "" {
			stub.DueDate = &dueText
		}
		if err := s.setControlDue(ctx, tx, actor, stub, in.ControlDueDate); err != nil {
			return nil, 0, err
		}
	}
	var versionID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO document_versions (id, document_id, number, created_by)
		VALUES (gen_random_uuid(), $1::uuid, 1, $2) RETURNING id::text
	`, docID, actor.UserID).Scan(&versionID); err != nil {
		return nil, 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET current_version_id = $2::uuid WHERE id = $1::uuid`, docID, versionID); err != nil {
		return nil, 0, err
	}
	if _, _, err := assignTypeNumber(ctx, tx, docID, actor.OrganizationCode, in.TypeCode, strings.TrimSpace(in.SubtypeCode)); err != nil {
		return nil, 0, err
	}
	if err := cloneDraftRouteOnCreate(ctx, tx, docID, in.TypeCode, actor.UserID, strings.TrimSpace(in.AddresseeUserID), colleagues); err != nil {
		return nil, 0, err
	}
	if directionCode != "" {
		var routeID *string
		if err := tx.QueryRow(ctx, `SELECT route_instance_id::text FROM documents WHERE id = $1::uuid`, docID).Scan(&routeID); err != nil {
			return nil, 0, err
		}
		if routeID != nil && *routeID != "" {
			if err := applyDirectionToDraftRoute(ctx, tx, *routeID, directionCode, actor.UserID); err != nil {
				return nil, 0, err
			}
		}
	}
	if domain == HRContourDomain {
		if err := ensurePersonalFileAndLink(ctx, tx, actor, docID, in.TypeCode, strings.TrimSpace(in.AddresseeUserID), colleagues, orgSnap); err != nil {
			return nil, 0, err
		}
	}
	var links []SourceLinkInput
	for _, l := range collectSourceLinks(in) {
		links = append(links, l)
	}
	toDoc := Document{ID: docID, TypeCode: in.TypeCode, Status: "Черновик", OrganizationCode: actor.OrganizationCode}
	for _, l := range links {
		fromDoc, err := loadDocument(ctx, tx, l.FromDocumentID, actor.UserID, actor.DepartmentCode)
		if err != nil {
			return nil, 0, fmt.Errorf("%w: исходный документ не найден", ErrInvalid)
		}
		if err := s.ensureRead(ctx, tx, actor, fromDoc); err != nil {
			return nil, 0, err
		}
		if err := validateDocumentLink(ctx, tx, fromDoc, toDoc, l.LinkType); err != nil {
			return nil, 0, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO document_links (id, from_document_id, to_document_id, link_type, created_by)
			VALUES (gen_random_uuid(), $1::uuid, $2::uuid, $3, $4)
		`, fromDoc.ID, docID, l.LinkType, actor.UserID); err != nil {
			return nil, 0, fmt.Errorf("%w: не удалось связать с исходным документом", ErrInvalid)
		}
		if in.TypeCode == "протокол" && fromDoc.TypeCode == "протокол" && l.LinkType == "основание" {
			if err := lockParentProtocol(ctx, tx, fromDoc.ID, docID, actor.UserID); err != nil {
				return nil, 0, err
			}
		}
	}
	if err := writeAudit(ctx, tx, docID, actor.UserID, "переход", "", "Черновик", ""); err != nil {
		return nil, 0, err
	}
	doc, err := loadDocument(ctx, tx, docID, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return nil, 0, err
	}
	body := mustJSON(doc)
	if err := insertIdempotency(ctx, tx, actor.UserID, idemKey, bodyHash, 201, body); err != nil {
		if isUnique(err) {
			_ = tx.Rollback(ctx)
			body, code, _, idemErr := s.loadIdempotency(ctx, actor.UserID, idemKey, bodyHash)
			return body, code, idemErr
		}
		return nil, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}
	return body, 201, nil
}

type ListFilter struct {
	StreamKind     string
	TypeCode       string
	SubtypeCode    string
	BusinessDomain string
	DirectionCode  string
	Status         string
	Bucket         string // my | on_control | all
	TagID          string
	People         string
	Query          string
	AuthorUserID   string
	CreatedFrom    string
	CreatedTo      string
}

func (s *Store) ListDocuments(ctx context.Context, actor Actor, limit int, cursor string, f ListFilter) (ListPage, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	cursorTime, cursorID, err := DecodeCursor(cursor)
	if err != nil {
		return ListPage{}, err
	}
	qPattern := ""
	if strings.TrimSpace(f.Query) != "" {
		qPattern = "%" + strings.TrimSpace(f.Query) + "%"
	}
	if err := validFilterDay(f.CreatedFrom); err != nil {
		return ListPage{}, err
	}
	if err := validFilterDay(f.CreatedTo); err != nil {
		return ListPage{}, err
	}
	viewDomains := actor.domainsAtLeast(ContourLevelView)
	// Для контура кадры применяются отдельные правила приватности.
	nonHRViewDomains := make([]string, 0, len(viewDomains))
	for _, d := range viewDomains {
		if d != HRContourDomain {
			nonHRViewDomains = append(nonHRViewDomains, d)
		}
	}
	isAdmin := actor.has("admin")
	hrFullView := isAdmin || (actor.hasContour(HRContourDomain, ContourLevelView) && len(actor.ContourTypeCodes[HRContourDomain]) == 0)
	var hrAllowedTypes []string
	if actor.hasContour(HRContourDomain, ContourLevelView) && len(actor.ContourTypeCodes[HRContourDomain]) > 0 {
		hrAllowedTypes = actor.ContourTypeCodes[HRContourDomain]
	}
	hrGeneralTypes := []string{"пвтр", "положение_пдн", "положение_оплата", "штатное_расписание", "график_отпусков", "коллективный_договор", "инструкция_от", "соут"}
	args := []any{actor.OrganizationCode, actor.canReadOrg(), actor.UserID,
		f.StreamKind, f.TypeCode, f.Status, f.Bucket, f.TagID, qPattern,
		nullTime(cursorTime), nullUUID(cursorID), actor.DepartmentCode, limit + 1,
		f.SubtypeCode, f.BusinessDomain, f.People, nonHRViewDomains,
		hrFullView, hrAllowedTypes, hrGeneralTypes, actor.has("manager"),
		isAdmin, strings.TrimSpace(f.DirectionCode),
		strings.TrimSpace(f.AuthorUserID), strings.TrimSpace(f.CreatedFrom), strings.TrimSpace(f.CreatedTo)}
	var ids []string
	var stamps []time.Time
	if actor.canReadOrg() {
		// Страница реестра идёт по индексу организации и даты, без EXISTS на каждую строку.
		ids, stamps, err = s.queryListIDs(ctx, contourPageSQL(), args...)
	} else {
		ids, stamps, err = s.queryListIDs(ctx, openListSQL(), args...)
	}
	if err != nil {
		return ListPage{}, err
	}
	if !isAdmin {
		extraIDs, extraStamps, extraErr := s.queryListIDs(ctx, ownDocsSQL(), args...)
		if extraErr != nil {
			return ListPage{}, extraErr
		}
		ids, stamps = mergeListIDs(limit+1, ids, stamps, extraIDs, extraStamps)
		partIDs, partStamps, partErr := s.queryParticipationIDs(ctx, args...)
		if partErr != nil {
			return ListPage{}, partErr
		}
		ids, stamps = mergeListIDs(limit+1, ids, stamps, partIDs, partStamps)
	}
	page := ListPage{}
	if len(ids) > limit {
		page.NextCursor = encodeCursor(stamps[limit-1], ids[limit-1])
		ids = ids[:limit]
	}
	items, err := loadDocumentHeads(ctx, s.pool, ids)
	if err != nil {
		return ListPage{}, err
	}
	page.Items = items
	if page.Items == nil {
		page.Items = []Document{}
	}
	return page, nil
}

func hrContourRowSQL() string {
	return `(
		$18::bool
		OR (cardinality($19::text[]) > 0 AND t.code = ANY($19::text[]))
		OR (t.code = ANY($20::text[]) AND d.status NOT IN ('Черновик', 'Отклонён'))
		OR ($21::bool AND $12::text <> '' AND t.code IN ('табель', 'график_сменности') AND d.addressee_department_code = $12::text)
	)`
}

// contourPageSQL — строки, которые сотрудник с правом читать организацию видит без проверки участия.
// Администратор видит и конфиденциальные карточки. Остальным этот предикат отдаёт неконфиденциальные
// документы вне кадров и кадровые по правилам строки.
func contourPageSQL() string {
	return `(
		$22::bool
		OR (
			$2::bool
			AND d.is_confidential = false
			AND (
				d.business_domain <> 'кадры'
				OR ` + hrContourRowSQL() + `
			)
		)
	)`
}

// openListSQL — неконфиденциальная страница сотрудника без права читать всю организацию.
// Предикат только по столбцам документа, чтобы LIMIT остановился на индексе.
func openListSQL() string {
	return `NOT $2::bool AND d.is_confidential = false AND (
		(d.business_domain <> 'кадры' AND (d.business_domain = 'общий' OR d.business_domain = 'проекты' OR d.business_domain = ANY($17::text[])))
		OR (d.business_domain = 'кадры' AND ` + hrContourRowSQL() + `)
	)`
}

func ownDocsSQL() string {
	return `(d.author_user_id = $3 OR d.addressee_user_id = $3)`
}

func (s *Store) queryParticipationIDs(ctx context.Context, args ...any) ([]string, []time.Time, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT d.id::text, d.created_at
		FROM documents d
		JOIN document_types t ON t.id = d.type_id
		WHERE d.organization_code = $1
		  AND d.id IN (
			SELECT st.document_id
			FROM step_tasks st
			WHERE st.assignee_user_id = $3 OR st.deputy_for_user_id = $3 OR st.delegated_from_user_id = $3
			UNION
			SELECT dg.document_id
			FROM document_grants dg
			WHERE dg.user_id = $3 AND dg.expires_at > now()
			UNION
			SELECT ce.protocol_document_id
			FROM calendar_events ce
			WHERE ce.protocol_document_id IS NOT NULL
			  AND (ce.owner_user_id = $3 OR ce.organizer_user_id = $3)
		  )
		`+listPageFiltersSQL(), args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var ids []string
	var stamps []time.Time
	for rows.Next() {
		var id string
		var createdAt time.Time
		if err := rows.Scan(&id, &createdAt); err != nil {
			return nil, nil, err
		}
		ids = append(ids, id)
		stamps = append(stamps, createdAt)
	}
	return ids, stamps, rows.Err()
}

func listPageFiltersSQL() string {
	return `
		  AND ($17::text[] IS NOT DISTINCT FROM $17::text[]) -- параметр доменов контура нужен и в коротком запросе
		  AND ($4::text = '' OR t.stream_kind = $4)
		  AND ($5::text = '' OR t.code = ANY(string_to_array($5, ',')))
		  AND ($14::text = '' OR d.subtype_code = $14)
		  AND ($15::text = '' OR d.business_domain = $15)
		  AND NOT ($4::text = 'внутренний' AND $15::text = '' AND d.business_domain = 'проекты')
		  AND ($23::text = '' OR d.direction_code = $23)
		  AND ($24::text = '' OR d.author_user_id = $24)
		  AND ($25::text = '' OR (d.created_at AT TIME ZONE 'Europe/Moscow')::date >= NULLIF($25::text, '')::date)
		  AND ($26::text = '' OR (d.created_at AT TIME ZONE 'Europe/Moscow')::date <= NULLIF($26::text, '')::date)
		  AND ($6::text = '' OR d.status = $6)
		  AND ($7::text <> 'my' OR d.author_user_id = $3)
		  AND ($7::text <> 'archive' OR d.status IN ('Исполнен', 'Закрыт (в деле)', 'Отклонён', 'Отозван автором'))
		  AND ($7::text <> 'on_control' OR (d.status NOT IN ('Черновик', 'Отклонён', 'Закрыт (в деле)')))
		  AND ($8::text = '' OR EXISTS (
		    SELECT 1 FROM document_tags dt
		    JOIN tags tg ON tg.id = dt.tag_id
		    WHERE dt.document_id = d.id AND tg.id::text = $8
		      AND (tg.scope = 'org' OR tg.department_code = $12)
		  ))
		  AND ($9::text = '' OR d.title ILIKE $9 OR d.body ILIKE $9 OR COALESCE(d.reg_number, '') ILIKE $9
		       OR d.counterparty_name ILIKE $9 OR d.service_name ILIKE $9 OR d.addressee_department_code ILIKE $9
		       OR d.external_number ILIKE $9 OR d.topic_text ILIKE $9
		       OR ($16::text <> '' AND (
		         d.author_user_id = ANY(string_to_array($16, ','))
		         OR d.addressee_user_id = ANY(string_to_array($16, ','))
		       )))
		  AND (
		    $10::timestamptz IS NULL
		    OR (d.created_at, d.id) < ($10::timestamptz, $11::uuid)
		  )
		  AND $2::bool IS NOT DISTINCT FROM $2::bool
		  AND $18::bool IS NOT DISTINCT FROM $18::bool
		  AND $19::text[] IS NOT DISTINCT FROM $19::text[]
		  AND $20::text[] IS NOT DISTINCT FROM $20::text[]
		  AND $21::bool IS NOT DISTINCT FROM $21::bool
		  AND $22::bool IS NOT DISTINCT FROM $22::bool
		ORDER BY d.created_at DESC, d.id DESC
		LIMIT $13`
}

func (s *Store) queryListIDs(ctx context.Context, visibility string, args ...any) ([]string, []time.Time, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT d.id::text, d.created_at
		FROM documents d
		JOIN document_types t ON t.id = d.type_id
		WHERE d.organization_code = $1
		  AND `+visibility+listPageFiltersSQL(), args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var ids []string
	var stamps []time.Time
	for rows.Next() {
		var id string
		var createdAt time.Time
		if err := rows.Scan(&id, &createdAt); err != nil {
			return nil, nil, err
		}
		ids = append(ids, id)
		stamps = append(stamps, createdAt)
	}
	return ids, stamps, rows.Err()
}

func mergeListIDs(limit int, aIDs []string, aStamps []time.Time, bIDs []string, bStamps []time.Time) ([]string, []time.Time) {
	type row struct {
		id string
		at time.Time
	}
	rows := make([]row, 0, len(aIDs)+len(bIDs))
	seen := make(map[string]struct{}, len(aIDs)+len(bIDs))
	push := func(ids []string, stamps []time.Time) {
		for i, id := range ids {
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			rows = append(rows, row{id: id, at: stamps[i]})
		}
	}
	push(aIDs, aStamps)
	push(bIDs, bStamps)
	sort.Slice(rows, func(i, j int) bool {
		if !rows[i].at.Equal(rows[j].at) {
			return rows[i].at.After(rows[j].at)
		}
		return rows[i].id > rows[j].id
	})
	if len(rows) > limit {
		rows = rows[:limit]
	}
	ids := make([]string, len(rows))
	stamps := make([]time.Time, len(rows))
	for i, row := range rows {
		ids[i] = row.id
		stamps[i] = row.at
	}
	return ids, stamps
}

func loadDocumentHeads(ctx context.Context, q querier, ids []string) ([]Document, error) {
	if len(ids) == 0 {
		return []Document{}, nil
	}
	rows, err := q.Query(ctx, `
		SELECT d.id::text, t.code, t.name, d.subtype_code, COALESCE(st.name, ''), d.business_domain,
		       t.stream_kind, d.title, d.status, d.importance,
		       d.organization_code, d.author_user_id, d.addressee_user_id, d.addressee_department_code,
		       d.counterparty_name, d.counterparty_inn, d.service_name, d.due_date, d.period_start, d.period_end, d.amount::float8,
		       d.reg_number, d.reg_date, d.case_id::text, COALESCE(cn.code || ' — ' || cn.title, ''),
		       d.completed_by_author_at, d.customer_contract, d.onec_sync_status,
		       d.route_started, d.route_instance_id::text, r.status, v.id::text, v.number, d.created_at,
		       COALESCE(d.target_departments, '{}'),
		       d.direction_code, COALESCE(dd.name, ''), d.is_confidential, d.external_number, d.external_date,
		       d.delivery_channel, d.is_claim, d.topic_text, d.instructed_by_user_id, d.valid_until
		FROM documents d
		JOIN document_types t ON t.id = d.type_id
		JOIN document_versions v ON v.id = d.current_version_id
		LEFT JOIN document_subtypes st ON st.code = d.subtype_code
		LEFT JOIN document_directions dd ON dd.code = d.direction_code
		LEFT JOIN routes r ON r.id = d.route_instance_id
		LEFT JOIN case_nomenclature cn ON cn.id = d.case_id
		WHERE d.id = ANY($1::uuid[])
	`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[string]Document{}
	for rows.Next() {
		var doc Document
		var dueDate, periodStart, periodEnd, externalDate, validUntil *time.Time
		var caseLabel string
		if err := rows.Scan(
			&doc.ID, &doc.TypeCode, &doc.TypeName, &doc.SubtypeCode, &doc.SubtypeName, &doc.BusinessDomain,
			&doc.StreamKind, &doc.Title, &doc.Status, &doc.Importance,
			&doc.OrganizationCode, &doc.AuthorUserID, &doc.AddresseeUserID, &doc.AddresseeDepartment, &doc.CounterpartyName,
			&doc.CounterpartyINN, &doc.ServiceName, &dueDate, &periodStart, &periodEnd, &doc.Amount,
			&doc.RegNumber, &doc.RegDate, &doc.CaseID, &caseLabel,
			&doc.CompletedByAuthorAt, &doc.CustomerContract, &doc.OnecSyncStatus,
			&doc.RouteStarted, &doc.RouteInstanceID, &doc.RouteStatus, &doc.VersionID, &doc.VersionNumber, &doc.CreatedAt,
			&doc.TargetDepartments,
			&doc.DirectionCode, &doc.DirectionName, &doc.IsConfidential, &doc.ExternalNumber, &externalDate,
			&doc.DeliveryChannel, &doc.IsClaim, &doc.TopicText, &doc.InstructedByUserID, &validUntil,
		); err != nil {
			return nil, err
		}
		doc.CaseLabel = caseLabel
		if dueDate != nil {
			formatted := dueDate.Format("2006-01-02")
			doc.DueDate = &formatted
		}
		if periodStart != nil {
			formatted := periodStart.Format("2006-01-02")
			doc.PeriodStart = &formatted
		}
		if periodEnd != nil {
			formatted := periodEnd.Format("2006-01-02")
			doc.PeriodEnd = &formatted
		}
		if externalDate != nil {
			formatted := externalDate.Format("2006-01-02")
			doc.ExternalDate = &formatted
		}
		if validUntil != nil {
			formatted := validUntil.Format("2006-01-02")
			doc.ValidUntil = &formatted
		}
		doc.Files = []FileInfo{}
		doc.MyTasks = []TaskInfo{}
		doc.RoutePath = []RouteStepView{}
		doc.Links = []DocumentLink{}
		doc.CommentsReviews = []CommentReview{}
		doc.PaperMovements = []PaperMovement{}
		doc.Tags = []TagInfo{}
		doc.Grants = []GrantInfo{}
		doc.AuditTrail = []AuditEntry{}
		byID[doc.ID] = doc
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]Document, 0, len(ids))
	for _, id := range ids {
		if doc, ok := byID[id]; ok {
			out = append(out, doc)
		}
	}
	return out, nil
}

func (s *Store) GetDocument(ctx context.Context, actor Actor, id string) (Document, error) {
	doc, err := loadDocument(ctx, s.pool, id, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return Document{}, err
	}
	if err := s.ensureRead(ctx, s.pool, actor, doc); err != nil {
		return Document{}, err
	}
	reopened, err := s.resumeHangingClosure(ctx, doc)
	if err != nil {
		return Document{}, err
	}
	if reopened {
		doc, err = loadDocument(ctx, s.pool, id, actor.UserID, actor.DepartmentCode)
		if err != nil {
			return Document{}, err
		}
	}
	doc.Files = filterVisibleFiles(actor, doc)
	return doc, nil
}

func canManageCardFiles(actor Actor, doc Document) bool {
	return doc.AuthorUserID == actor.UserID ||
		actor.has("admin") ||
		actor.canEdit() ||
		actor.hasContourForType(doc.BusinessDomain, ContourLevelLead, doc.TypeCode)
}

func canSeeFile(actor Actor, doc Document, f FileInfo) bool {
	if canManageCardFiles(actor, doc) {
		return true
	}
	if f.UploadedBy != "" && f.UploadedBy == actor.UserID {
		return true
	}
	for _, uid := range f.VisibleTo {
		if uid == actor.UserID {
			return true
		}
	}
	return false
}

func filterVisibleFiles(actor Actor, doc Document) []FileInfo {
	if len(doc.Files) == 0 {
		return []FileInfo{}
	}
	out := make([]FileInfo, 0, len(doc.Files))
	for _, f := range doc.Files {
		if canSeeFile(actor, doc, f) {
			out = append(out, f)
		}
	}
	return out
}

func clipAudit(s string) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > 240 {
		return string(runes[:240]) + "…"
	}
	return s
}

func auditPair(from, to string) (string, string, bool) {
	from, to = clipAudit(from), clipAudit(to)
	return from, to, from != to
}

func auditField(ctx context.Context, tx pgx.Tx, id, userID, field, from, to string) error {
	from, to, changed := auditPair(from, to)
	if !changed {
		return nil
	}
	return writeAudit(ctx, tx, id, userID, "изменение", from, to, field)
}

func amountAudit(v *float64) string {
	if v == nil || *v == 0 {
		return ""
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

func dueAudit(v *string) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(*v)
}

type PatchInput struct {
	Title               *string        `json:"title"`
	Body                *string        `json:"body"`
	Importance          *string        `json:"importance"`
	BusinessDomain      *string        `json:"business_domain"`
	DirectionCode       *string        `json:"direction_code"`
	IsConfidential      *bool          `json:"is_confidential"`
	ExternalNumber      *string        `json:"external_number"`
	ExternalDate        *string        `json:"external_date"`
	DeliveryChannel     *string        `json:"delivery_channel"`
	IsClaim             *bool          `json:"is_claim"`
	TopicText           *string        `json:"topic_text"`
	InstructedByUserID  *string        `json:"instructed_by_user_id"`
	ValidUntil          *string        `json:"valid_until"`
	ProtocolData        map[string]any `json:"protocol_data,omitempty"`
	CounterpartyINN     *string        `json:"counterparty_inn"`
	CounterpartyName    *string        `json:"counterparty_name"`
	ServiceName         *string        `json:"service_name"`
	AddresseeUserID     *string        `json:"addressee_user_id"`
	DueDate             *string        `json:"due_date"`
	ControlDueDate      *string        `json:"control_due_date"`
	PeriodStart         *string        `json:"period_start"`
	PeriodEnd           *string        `json:"period_end"`
	AddresseeDepartment *string        `json:"addressee_department_code"`
	Amount              *float64       `json:"amount"`
	TargetDepartments   *[]string      `json:"target_departments"`
}

func (s *Store) PatchDocument(ctx context.Context, actor Actor, id string, in PatchInput) (Document, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Document{}, err
	}
	defer tx.Rollback(ctx)
	doc, err := loadDocument(ctx, tx, id, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return Document{}, err
	}
	if doc.OrganizationCode != actor.OrganizationCode || doc.Status == "Закрыт (в деле)" {
		return Document{}, ErrForbidden
	}
	if err := checkProtocolEditable(doc); err != nil {
		return Document{}, err
	}
	editable := doc.Status != "Закрыт (в деле)" && doc.Status != "Отклонён" && (doc.AuthorUserID == actor.UserID || actor.has("admin") || (doc.BusinessDomain != HRContourDomain && actor.canEdit()) || actor.hasContourForType(doc.BusinessDomain, ContourLevelLead, doc.TypeCode))
	if !editable && (in.DirectionCode != nil || in.IsConfidential != nil || in.ExternalNumber != nil || in.ExternalDate != nil || in.DeliveryChannel != nil || in.IsClaim != nil || in.TopicText != nil || in.InstructedByUserID != nil || in.ValidUntil != nil || in.ProtocolData != nil) {
		return Document{}, ErrForbidden
	}
	if in.Title != nil {
		if !editable {
			return Document{}, ErrForbidden
		}
		title := strings.TrimSpace(*in.Title)
		if title == "" {
			return Document{}, fmt.Errorf("%w: пустой заголовок", ErrInvalid)
		}
		if _, err := tx.Exec(ctx, `UPDATE documents SET title = $2, updated_at = now() WHERE id = $1::uuid`, id, title); err != nil {
			return Document{}, err
		}
		if err := auditField(ctx, tx, id, actor.UserID, "заголовок", doc.Title, title); err != nil {
			return Document{}, err
		}
	}
	if in.Body != nil {
		if !editable {
			return Document{}, ErrForbidden
		}
		body := strings.TrimSpace(*in.Body)
		if _, err := tx.Exec(ctx, `UPDATE documents SET body = $2, updated_at = now() WHERE id = $1::uuid`, id, body); err != nil {
			return Document{}, err
		}
		if err := auditField(ctx, tx, id, actor.UserID, "содержание", doc.Body, body); err != nil {
			return Document{}, err
		}
	}
	if in.Importance != nil {
		switch *in.Importance {
		case "обычная", "повышенная", "немедленная":
		default:
			return Document{}, fmt.Errorf("%w: неизвестная важность", ErrInvalid)
		}
		if doc.RouteStarted && !actor.canEdit() {
			return Document{}, fmt.Errorf("%w: после старта важность меняет только делопроизводитель или право изменения", ErrForbidden)
		}
		if !doc.RouteStarted && doc.AuthorUserID != actor.UserID && !actor.canEdit() {
			return Document{}, ErrForbidden
		}
		if _, err := tx.Exec(ctx, `UPDATE documents SET importance = $2, updated_at = now() WHERE id = $1::uuid`, id, *in.Importance); err != nil {
			return Document{}, err
		}
		if err := auditField(ctx, tx, id, actor.UserID, "важность", doc.Importance, *in.Importance); err != nil {
			return Document{}, err
		}
	}
	if in.BusinessDomain != nil {
		if doc.AuthorUserID != actor.UserID && !actor.canEdit() {
			return Document{}, ErrForbidden
		}
		domain := strings.TrimSpace(*in.BusinessDomain)
		if IsProjectType(doc.TypeCode) {
			domain = ProjectContourDomain
		}
		if domain == ProjectContourDomain && !IsProjectType(doc.TypeCode) {
			return Document{}, fmt.Errorf("%w: контур проектов только у проектных документов", ErrInvalid)
		}
		if domain != "" {
			if err := validateDomain(domain); err != nil {
				return Document{}, err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE documents SET business_domain = $2, updated_at = now() WHERE id = $1::uuid`, id, domain); err != nil {
			return Document{}, err
		}
		if err := auditField(ctx, tx, id, actor.UserID, "контур", doc.BusinessDomain, domain); err != nil {
			return Document{}, err
		}
	}
	if in.CounterpartyINN != nil || in.Amount != nil {
		innVal := ""
		if in.CounterpartyINN != nil {
			innVal = *in.CounterpartyINN
		}
		var amountCheck *float64
		if in.Amount != nil && *in.Amount != 0 {
			amountCheck = in.Amount
		}
		if err := validateFormatFields(innVal, amountCheck); err != nil {
			return Document{}, err
		}
	}
	if editable {
		if in.DirectionCode != nil {
			dirCode := strings.TrimSpace(*in.DirectionCode)
			if dirCode != "" {
				if _, err := loadDirection(ctx, tx, dirCode); errors.Is(err, ErrNotFound) {
					return Document{}, fmt.Errorf("%w: неизвестное направление %s", ErrInvalid, dirCode)
				} else if err != nil {
					return Document{}, err
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE documents SET direction_code = $2, updated_at = now() WHERE id = $1::uuid`, id, dirCode); err != nil {
				return Document{}, err
			}
			if err := auditField(ctx, tx, id, actor.UserID, "направление", doc.DirectionCode, dirCode); err != nil {
				return Document{}, err
			}
			if !doc.RouteStarted && dirCode != doc.DirectionCode {
				routeID, err := ensureDraftRouteInstance(ctx, tx, doc)
				if err != nil {
					return Document{}, err
				}
				if routeID != "" {
					if err := applyDirectionToDraftRoute(ctx, tx, routeID, dirCode, doc.AuthorUserID); err != nil {
						return Document{}, err
					}
				}
			}
		}
		if in.IsConfidential != nil {
			if _, err := tx.Exec(ctx, `UPDATE documents SET is_confidential = $2, updated_at = now() WHERE id = $1::uuid`, id, *in.IsConfidential); err != nil {
				return Document{}, err
			}
			if err := auditField(ctx, tx, id, actor.UserID, "конфиденциальность", strconv.FormatBool(doc.IsConfidential), strconv.FormatBool(*in.IsConfidential)); err != nil {
				return Document{}, err
			}
		}
		if in.ExternalNumber != nil {
			extNum := strings.TrimSpace(*in.ExternalNumber)
			if _, err := tx.Exec(ctx, `UPDATE documents SET external_number = $2, updated_at = now() WHERE id = $1::uuid`, id, extNum); err != nil {
				return Document{}, err
			}
			if err := auditField(ctx, tx, id, actor.UserID, "внешний номер", doc.ExternalNumber, extNum); err != nil {
				return Document{}, err
			}
		}
		if in.ExternalDate != nil {
			rawExt := strings.TrimSpace(*in.ExternalDate)
			var parsedExt *time.Time
			if rawExt != "" {
				t, err := time.Parse("2006-01-02", rawExt)
				if err != nil {
					return Document{}, fmt.Errorf("%w: дата внешнего документа должна быть в формате ГГГГ-ММ-ДД", ErrInvalid)
				}
				parsedExt = &t
			}
			if _, err := tx.Exec(ctx, `UPDATE documents SET external_date = $2, updated_at = now() WHERE id = $1::uuid`, id, parsedExt); err != nil {
				return Document{}, err
			}
			var nextExt *string
			if parsedExt != nil {
				formatted := parsedExt.Format("2006-01-02")
				nextExt = &formatted
			}
			if err := auditField(ctx, tx, id, actor.UserID, "дата внешнего документа", dueAudit(doc.ExternalDate), dueAudit(nextExt)); err != nil {
				return Document{}, err
			}
		}
		if in.DeliveryChannel != nil {
			ch := strings.TrimSpace(*in.DeliveryChannel)
			if _, err := tx.Exec(ctx, `UPDATE documents SET delivery_channel = $2, updated_at = now() WHERE id = $1::uuid`, id, ch); err != nil {
				return Document{}, err
			}
			if err := auditField(ctx, tx, id, actor.UserID, "канал доставки", doc.DeliveryChannel, ch); err != nil {
				return Document{}, err
			}
		}
		if in.IsClaim != nil {
			if _, err := tx.Exec(ctx, `UPDATE documents SET is_claim = $2, updated_at = now() WHERE id = $1::uuid`, id, *in.IsClaim); err != nil {
				return Document{}, err
			}
			if err := auditField(ctx, tx, id, actor.UserID, "претензия", strconv.FormatBool(doc.IsClaim), strconv.FormatBool(*in.IsClaim)); err != nil {
				return Document{}, err
			}
		}
		if in.TopicText != nil {
			topic := strings.TrimSpace(*in.TopicText)
			if _, err := tx.Exec(ctx, `UPDATE documents SET topic_text = $2, updated_at = now() WHERE id = $1::uuid`, id, topic); err != nil {
				return Document{}, err
			}
			if err := auditField(ctx, tx, id, actor.UserID, "тема", doc.TopicText, topic); err != nil {
				return Document{}, err
			}
		}
		if in.InstructedByUserID != nil {
			inst := strings.TrimSpace(*in.InstructedByUserID)
			if _, err := tx.Exec(ctx, `UPDATE documents SET instructed_by_user_id = $2, updated_at = now() WHERE id = $1::uuid`, id, inst); err != nil {
				return Document{}, err
			}
			if err := auditField(ctx, tx, id, actor.UserID, "по поручению", doc.InstructedByUserID, inst); err != nil {
				return Document{}, err
			}
		}
		if in.ValidUntil != nil {
			rawValid := strings.TrimSpace(*in.ValidUntil)
			var parsedValid *time.Time
			if rawValid != "" {
				t, err := time.Parse("2006-01-02", rawValid)
				if err != nil {
					return Document{}, fmt.Errorf("%w: срок действия договора должен быть в формате ГГГГ-ММ-ДД", ErrInvalid)
				}
				parsedValid = &t
			}
			if _, err := tx.Exec(ctx, `UPDATE documents SET valid_until = $2, updated_at = now() WHERE id = $1::uuid`, id, parsedValid); err != nil {
				return Document{}, err
			}
			var nextValid *string
			if parsedValid != nil {
				formatted := parsedValid.Format("2006-01-02")
				nextValid = &formatted
			}
			if err := auditField(ctx, tx, id, actor.UserID, "действует до", dueAudit(doc.ValidUntil), dueAudit(nextValid)); err != nil {
				return Document{}, err
			}
		}
		if in.ProtocolData != nil {
			merged := map[string]any{}
			for k, v := range doc.ProtocolData {
				merged[k] = v
			}
			for k, v := range in.ProtocolData {
				merged[k] = v
			}
			if doc.ProtocolData != nil {
				if _, hasNotes := merged["service_notes"]; !hasNotes {
					if prevNotes, ok := doc.ProtocolData["service_notes"]; ok {
						merged["service_notes"] = prevNotes
					}
				}
				if lockedBy := strVal(doc.ProtocolData["locked_by_next_protocol_id"]); lockedBy != "" {
					merged["locked_by_next_protocol_id"] = lockedBy
				}
			}
			protoBytes, err := json.Marshal(merged)
			if err != nil {
				return Document{}, fmt.Errorf("%w: некорректные данные протокола", ErrInvalid)
			}
			if _, err := tx.Exec(ctx, `UPDATE documents SET protocol_data = $2::jsonb, updated_at = now() WHERE id = $1::uuid`, id, protoBytes); err != nil {
				return Document{}, err
			}
			if err := writeAudit(ctx, tx, id, actor.UserID, "изменение", "", "обновлены данные протокола", "протокол"); err != nil {
				return Document{}, err
			}
		}
		if in.CounterpartyINN != nil {
			inn := strings.TrimSpace(*in.CounterpartyINN)
			if _, err := tx.Exec(ctx, `UPDATE documents SET counterparty_inn = $2, updated_at = now() WHERE id = $1::uuid`, id, inn); err != nil {
				return Document{}, err
			}
			if err := auditField(ctx, tx, id, actor.UserID, "ИНН", doc.CounterpartyINN, inn); err != nil {
				return Document{}, err
			}
		}
		if in.CounterpartyName != nil {
			name := strings.TrimSpace(*in.CounterpartyName)
			if _, err := tx.Exec(ctx, `UPDATE documents SET counterparty_name = $2, updated_at = now() WHERE id = $1::uuid`, id, name); err != nil {
				return Document{}, err
			}
			if err := auditField(ctx, tx, id, actor.UserID, "контрагент", doc.CounterpartyName, name); err != nil {
				return Document{}, err
			}
		}
		if in.ServiceName != nil {
			service := strings.TrimSpace(*in.ServiceName)
			if _, err := tx.Exec(ctx, `UPDATE documents SET service_name = $2, updated_at = now() WHERE id = $1::uuid`, id, service); err != nil {
				return Document{}, err
			}
			if err := auditField(ctx, tx, id, actor.UserID, "служба", doc.ServiceName, service); err != nil {
				return Document{}, err
			}
		}
		if in.AddresseeUserID != nil {
			addressee := strings.TrimSpace(*in.AddresseeUserID)
			if _, err := tx.Exec(ctx, `UPDATE documents SET addressee_user_id = $2, updated_at = now() WHERE id = $1::uuid`, id, addressee); err != nil {
				return Document{}, err
			}
			if err := auditField(ctx, tx, id, actor.UserID, "адресат", doc.AddresseeUserID, addressee); err != nil {
				return Document{}, err
			}
		}
		if in.AddresseeDepartment != nil {
			department := strings.TrimSpace(*in.AddresseeDepartment)
			if _, err := tx.Exec(ctx, `UPDATE documents SET addressee_department_code = $2, updated_at = now() WHERE id = $1::uuid`, id, department); err != nil {
				return Document{}, err
			}
			if err := auditField(ctx, tx, id, actor.UserID, "отдел", doc.AddresseeDepartment, department); err != nil {
				return Document{}, err
			}
		}
		if in.TargetDepartments != nil {
			depts := *in.TargetDepartments
			if depts == nil {
				depts = []string{}
			}
			if _, err := tx.Exec(ctx, `UPDATE documents SET target_departments = $2, updated_at = now() WHERE id = $1::uuid`, id, depts); err != nil {
				return Document{}, err
			}
		}
		if in.DueDate != nil {
			if doc.RouteStarted {
				return Document{}, fmt.Errorf("%w: после старта срок меняет согласующий или запрос на перенос", ErrForbidden)
			}
			rawDue := strings.TrimSpace(*in.DueDate)
			var parsedDue *time.Time
			if rawDue != "" {
				t, err := time.Parse("2006-01-02", rawDue)
				if err != nil {
					return Document{}, fmt.Errorf("%w: срок должен быть в формате ГГГГ-ММ-ДД", ErrInvalid)
				}
				parsedDue = &t
			}
			if _, err := tx.Exec(ctx, `UPDATE documents SET due_date = $2, updated_at = now() WHERE id = $1::uuid`, id, parsedDue); err != nil {
				return Document{}, err
			}
			var nextDue *string
			if parsedDue != nil {
				formatted := parsedDue.Format("2006-01-02")
				nextDue = &formatted
			}
			if err := auditField(ctx, tx, id, actor.UserID, "срок", dueAudit(doc.DueDate), dueAudit(nextDue)); err != nil {
				return Document{}, err
			}
			doc.DueDate = nextDue
			if err := clearControlIfNotBefore(ctx, tx, id, actor.UserID, dueAudit(nextDue), doc.ControlDueDate); err != nil {
				return Document{}, err
			}
		}
		if in.PeriodStart != nil {
			rawStart := strings.TrimSpace(*in.PeriodStart)
			var parsedStart *time.Time
			if rawStart != "" {
				t, err := time.Parse("2006-01-02", rawStart)
				if err != nil {
					return Document{}, fmt.Errorf("%w: дата начала должна быть в формате ГГГГ-ММ-ДД", ErrInvalid)
				}
				parsedStart = &t
			}
			if _, err := tx.Exec(ctx, `UPDATE documents SET period_start = $2, updated_at = now() WHERE id = $1::uuid`, id, parsedStart); err != nil {
				return Document{}, err
			}
			var nextStart *string
			if parsedStart != nil {
				formatted := parsedStart.Format("2006-01-02")
				nextStart = &formatted
			}
			if err := auditField(ctx, tx, id, actor.UserID, "дата начала", dueAudit(doc.PeriodStart), dueAudit(nextStart)); err != nil {
				return Document{}, err
			}
		}
		if in.PeriodEnd != nil {
			rawEnd := strings.TrimSpace(*in.PeriodEnd)
			var parsedEnd *time.Time
			if rawEnd != "" {
				t, err := time.Parse("2006-01-02", rawEnd)
				if err != nil {
					return Document{}, fmt.Errorf("%w: дата окончания должна быть в формате ГГГГ-ММ-ДД", ErrInvalid)
				}
				parsedEnd = &t
			}
			if _, err := tx.Exec(ctx, `UPDATE documents SET period_end = $2, updated_at = now() WHERE id = $1::uuid`, id, parsedEnd); err != nil {
				return Document{}, err
			}
			var nextEnd *string
			if parsedEnd != nil {
				formatted := parsedEnd.Format("2006-01-02")
				nextEnd = &formatted
			}
			if err := auditField(ctx, tx, id, actor.UserID, "дата окончания", dueAudit(doc.PeriodEnd), dueAudit(nextEnd)); err != nil {
				return Document{}, err
			}
		}
		if in.Amount != nil {
			var nextAmount *float64
			if *in.Amount == 0 {
				if _, err := tx.Exec(ctx, `UPDATE documents SET amount = NULL, updated_at = now() WHERE id = $1::uuid`, id); err != nil {
					return Document{}, err
				}
			} else {
				nextAmount = in.Amount
				if _, err := tx.Exec(ctx, `UPDATE documents SET amount = $2, updated_at = now() WHERE id = $1::uuid`, id, *in.Amount); err != nil {
					return Document{}, err
				}
			}
			if err := auditField(ctx, tx, id, actor.UserID, "сумма", amountAudit(doc.Amount), amountAudit(nextAmount)); err != nil {
				return Document{}, err
			}
		}
	}
	if in.ControlDueDate != nil {
		official := dueAudit(doc.DueDate)
		if in.DueDate != nil && !doc.RouteStarted {
			official = strings.TrimSpace(*in.DueDate)
		}
		doc.DueDate = nil
		if official != "" {
			doc.DueDate = &official
		}
		if err := s.setControlDue(ctx, tx, actor, doc, *in.ControlDueDate); err != nil {
			return Document{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Document{}, err
	}
	return loadDocument(ctx, s.pool, id, actor.UserID, actor.DepartmentCode)
}

func (s *Store) Register(ctx context.Context, actor Actor, id, idemKey, bodyHash string) ([]byte, int, error) {
	if !actor.canRegister() {
		return nil, 0, ErrForbidden
	}
	if body, code, ok, err := s.loadIdempotency(ctx, actor.UserID, idemKey, bodyHash); err != nil || ok {
		return body, code, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer tx.Rollback(ctx)
	doc, err := loadDocument(ctx, tx, id, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return nil, 0, err
	}
	if doc.OrganizationCode != actor.OrganizationCode {
		return nil, 0, ErrForbidden
	}
	if doc.Status == "Отклонён" || doc.Status == "Закрыт (в деле)" {
		return nil, 0, fmt.Errorf("%w: документ нельзя регистрировать", ErrConflict)
	}
	var hasBlockingSign bool
	if doc.RouteInstanceID != nil {
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM route_steps WHERE route_id = $1::uuid AND kind = 'signing' AND is_blocking = true
			)
		`, *doc.RouteInstanceID).Scan(&hasBlockingSign); err != nil {
			return nil, 0, err
		}
	} else {
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM route_steps s
				JOIN routes r ON r.id = s.route_id
				JOIN document_types t ON t.id = r.type_id
				WHERE t.code = $1 AND r.is_template = true AND r.status = 'действует'
				  AND s.kind = 'signing' AND s.is_blocking = true
			)
		`, doc.TypeCode).Scan(&hasBlockingSign); err != nil {
			return nil, 0, err
		}
	}
	if hasBlockingSign && doc.Status != "Подписан" {
		var signed bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM step_tasks t
				JOIN route_steps s ON s.id = t.step_id
				WHERE t.document_id = $1::uuid AND s.kind = 'signing' AND t.state = 'подписано'
			)
		`, id).Scan(&signed); err != nil {
			return nil, 0, err
		}
		if !signed {
			return nil, 0, fmt.Errorf("%w: регистрация канцелярией возможна только после подписания документа", ErrConflict)
		}
	}
	number := ""
	if doc.RegNumber != nil {
		number = *doc.RegNumber
	}
	year := time.Now().UTC().Year()
	if number == "" {
		var err error
		number, year, err = assignTypeNumber(ctx, tx, id, actor.OrganizationCode, doc.TypeCode, doc.SubtypeCode)
		if err != nil {
			return nil, 0, err
		}
	}
	if doc.Status == "Зарегистрирован" {
		return nil, 0, fmt.Errorf("%w: номер уже присвоен", ErrConflict)
	}
	kind := streamKind(doc.TypeCode)
	journalID, err := ensureJournal(ctx, tx, actor.OrganizationCode, kind)
	if err != nil {
		return nil, 0, err
	}
	now := time.Now().UTC()
	if _, err := tx.Exec(ctx, `
		UPDATE documents
		SET journal_id = $2::uuid, reg_number = $3, reg_date = COALESCE(reg_date, $4), reg_year = $5,
		    status = 'Зарегистрирован', onec_sync_status = 'ожидает', updated_at = now()
		WHERE id = $1::uuid
	`, id, journalID, number, now, year); err != nil {
		return nil, 0, err
	}
	payload := mustJSON(map[string]any{
		"document_id": id,
		"type_code":   doc.TypeCode,
		"reg_number":  number,
		"reg_date":    now,
		"title":       doc.Title,
	})
	if _, err := tx.Exec(ctx, `
		INSERT INTO outbox_events (id, document_id, event_type, idempotency_key, status, next_retry_at, payload)
		VALUES (gen_random_uuid(), $1::uuid, 'registration', $2, 'ожидает', now(), $3)
	`, id, idemKey, string(payload)); err != nil {
		return nil, 0, err
	}
	if err := writeAudit(ctx, tx, id, actor.UserID, "переход", doc.Status, "Зарегистрирован", ""); err != nil {
		return nil, 0, err
	}
	updated, err := loadDocument(ctx, tx, id, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return nil, 0, err
	}
	body := mustJSON(updated)
	if err := insertIdempotency(ctx, tx, actor.UserID, idemKey, bodyHash, 200, body); err != nil {
		if isUnique(err) {
			_ = tx.Rollback(ctx)
			body, code, _, idemErr := s.loadIdempotency(ctx, actor.UserID, idemKey, bodyHash)
			return body, code, idemErr
		}
		return nil, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}
	return body, 200, nil
}

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// openByRole — право открыть карточку без проверки участия в маршруте.
// Уровень view и общий контур дают только реестр, не содержимое.
func openByRole(actor Actor, doc Document) bool {
	if doc.OrganizationCode != actor.OrganizationCode {
		return false
	}
	if actor.has("admin") {
		return true
	}
	if doc.AuthorUserID == actor.UserID || doc.AddresseeUserID == actor.UserID {
		return true
	}
	if doc.IsConfidential {
		return actor.has("admin")
	}
	if doc.BusinessDomain == ProjectContourDomain {
		return !doc.IsConfidential
	}
	if doc.BusinessDomain == HRContourDomain {
		if actor.has("admin") || actor.hasContourForType(HRContourDomain, ContourLevelCards, doc.TypeCode) {
			return true
		}
		if IsHRGeneralAct(doc.TypeCode) && doc.Status != "Черновик" && doc.Status != "Отклонён" {
			return true
		}
		return IsHRDeptReport(doc.TypeCode) && actor.has("manager") && actor.DepartmentCode != "" && doc.AddresseeDepartment == actor.DepartmentCode
	}
	return actor.canReadOrg() || actor.hasContour(doc.BusinessDomain, ContourLevelCards)
}

func (s *Store) hideClosedBodies(ctx context.Context, actor Actor, docs []Document) error {
	ids := make([]string, 0)
	for i := range docs {
		if !openByRole(actor, docs[i]) {
			ids = append(ids, docs[i].ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT d.id::text
		FROM documents d
		WHERE d.id = ANY($1::uuid[])
		  AND (
		    EXISTS (
		      SELECT 1 FROM step_tasks st
		      WHERE st.document_id = d.id
		        AND (st.assignee_user_id = $2 OR st.deputy_for_user_id = $2 OR st.delegated_from_user_id = $2)
		    )
		    OR (d.route_instance_id IS NOT NULL AND (d.route_started = true OR d.is_confidential = true) AND EXISTS (
		      SELECT 1 FROM route_steps rs
		      WHERE rs.route_id = d.route_instance_id AND rs.assignee_user_id = $2
		    ))
		    OR EXISTS (
		      SELECT 1 FROM document_grants dg
		      WHERE dg.document_id = d.id AND dg.user_id = $2 AND dg.expires_at > now()
		    )
		    OR `+meetingOrProtocolParticipantSQL("d", "$2")+`
		  )
	`, ids, actor.UserID)
	if err != nil {
		return err
	}
	defer rows.Close()
	open := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		open[id] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range docs {
		if !openByRole(actor, docs[i]) && !open[docs[i].ID] {
			docs[i].Body = ""
		}
	}
	return nil
}

func (s *Store) ensureRead(ctx context.Context, q querier, actor Actor, doc Document) error {
	if doc.OrganizationCode != actor.OrganizationCode {
		return ErrForbidden
	}
	if openByRole(actor, doc) {
		return nil
	}
	var ok bool
	if err := q.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1
			FROM documents d
			WHERE d.id = $1::uuid
			  AND (
			    EXISTS (
			      SELECT 1 FROM step_tasks st
			      WHERE st.document_id = d.id
			        AND (st.assignee_user_id = $2 OR st.deputy_for_user_id = $2 OR st.delegated_from_user_id = $2)
			    )
			    OR (d.route_instance_id IS NOT NULL AND (d.route_started = true OR d.is_confidential = true) AND EXISTS (
			      SELECT 1 FROM route_steps rs
			      WHERE rs.route_id = d.route_instance_id AND rs.assignee_user_id = $2
			    ))
			    OR EXISTS (
			      SELECT 1 FROM document_grants dg
			      WHERE dg.document_id = d.id AND dg.user_id = $2 AND dg.expires_at > now()
			    )
			    OR `+meetingOrProtocolParticipantSQL("d", "$2")+`
			  )
		)
	`, doc.ID, actor.UserID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: содержимое карточки вам не открыто", ErrForbidden)
	}
	return nil
}

func loadDocument(ctx context.Context, q querier, id, viewer, viewerDept string) (Document, error) {
	var doc Document
	var dueDate, controlDue, periodStart, periodEnd, externalDate, validUntil *time.Time
	var caseLabel string
	var snapRaw, protoRaw []byte
	err := q.QueryRow(ctx, `
		SELECT d.id::text, t.code, t.name, d.subtype_code, COALESCE(st.name, ''), d.business_domain,
		       t.stream_kind, d.title, d.body, d.status, d.importance,
		       d.organization_code, d.author_user_id, d.addressee_user_id, d.addressee_department_code,
		       d.counterparty_name,
		       d.counterparty_inn, d.service_name, d.due_date, d.control_due_date, d.period_start, d.period_end, d.amount::float8,
		       d.reg_number, d.reg_date, d.case_id::text, COALESCE(cn.code || ' — ' || cn.title, ''),
		       d.completed_by_author_at, d.customer_contract, d.onec_sync_status,
		       d.route_started, d.route_instance_id::text, r.status, v.id::text, v.number, d.created_at,
		       COALESCE(d.target_departments, '{}'), d.org_snapshot,
		       d.direction_code, COALESCE(dd.name, ''), d.is_confidential, d.external_number, d.external_date,
		       d.delivery_channel, d.is_claim, d.topic_text, d.instructed_by_user_id, d.valid_until,
		       COALESCE(d.protocol_data, '{}'::jsonb)
		FROM documents d
		JOIN document_types t ON t.id = d.type_id
		JOIN document_versions v ON v.id = d.current_version_id
		LEFT JOIN document_subtypes st ON st.code = d.subtype_code
		LEFT JOIN document_directions dd ON dd.code = d.direction_code
		LEFT JOIN routes r ON r.id = d.route_instance_id
		LEFT JOIN case_nomenclature cn ON cn.id = d.case_id
		WHERE d.id = $1::uuid
	`, id).Scan(
		&doc.ID, &doc.TypeCode, &doc.TypeName, &doc.SubtypeCode, &doc.SubtypeName, &doc.BusinessDomain,
		&doc.StreamKind, &doc.Title, &doc.Body, &doc.Status, &doc.Importance,
		&doc.OrganizationCode, &doc.AuthorUserID, &doc.AddresseeUserID, &doc.AddresseeDepartment, &doc.CounterpartyName,
		&doc.CounterpartyINN, &doc.ServiceName, &dueDate, &controlDue, &periodStart, &periodEnd, &doc.Amount,
		&doc.RegNumber, &doc.RegDate, &doc.CaseID, &caseLabel,
		&doc.CompletedByAuthorAt, &doc.CustomerContract, &doc.OnecSyncStatus,
		&doc.RouteStarted, &doc.RouteInstanceID, &doc.RouteStatus, &doc.VersionID, &doc.VersionNumber, &doc.CreatedAt,
		&doc.TargetDepartments, &snapRaw,
		&doc.DirectionCode, &doc.DirectionName, &doc.IsConfidential, &doc.ExternalNumber, &externalDate,
		&doc.DeliveryChannel, &doc.IsClaim, &doc.TopicText, &doc.InstructedByUserID, &validUntil,
		&protoRaw,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, ErrNotFound
	}
	if err != nil {
		return Document{}, err
	}
	if len(snapRaw) > 0 {
		var snap OrganizationProfile
		if json.Unmarshal(snapRaw, &snap) == nil {
			doc.OrgSnapshot = &snap
		}
	}
	if len(protoRaw) > 0 && string(protoRaw) != "{}" {
		var pd map[string]any
		if json.Unmarshal(protoRaw, &pd) == nil && len(pd) > 0 {
			doc.ProtocolData = pd
		}
	}
	doc.CaseLabel = caseLabel
	if dueDate != nil {
		formatted := dueDate.Format("2006-01-02")
		doc.DueDate = &formatted
	}
	if controlDue != nil {
		formatted := controlDue.Format("2006-01-02")
		doc.ControlDueDate = &formatted
	}
	_ = q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM control_reminders WHERE document_id = $1::uuid AND state = 'назначена')`, id).Scan(&doc.ControlReminderOpen)
	if periodStart != nil {
		formatted := periodStart.Format("2006-01-02")
		doc.PeriodStart = &formatted
	}
	if periodEnd != nil {
		formatted := periodEnd.Format("2006-01-02")
		doc.PeriodEnd = &formatted
	}
	if externalDate != nil {
		formatted := externalDate.Format("2006-01-02")
		doc.ExternalDate = &formatted
	}
	if validUntil != nil {
		formatted := validUntil.Format("2006-01-02")
		doc.ValidUntil = &formatted
	}

	files, err := q.Query(ctx, `
		SELECT f.id::text, f.name, f.size_bytes, f.sha256, ver.number, COALESCE(f.uploaded_by, ''),
		       COALESCE((SELECT array_agg(fa.user_id ORDER BY fa.user_id) FROM file_access fa WHERE fa.file_id = f.id), '{}')
		FROM files f
		JOIN document_versions ver ON ver.id = f.version_id
		WHERE f.document_id = $1::uuid
		ORDER BY ver.number, f.uploaded_at
	`, id)
	if err != nil {
		return Document{}, err
	}
	defer files.Close()
	for files.Next() {
		var file FileInfo
		if err := files.Scan(&file.ID, &file.Name, &file.SizeBytes, &file.SHA256, &file.VersionNumber, &file.UploadedBy, &file.VisibleTo); err != nil {
			return Document{}, err
		}
		if file.VisibleTo == nil {
			file.VisibleTo = []string{}
		}
		doc.Files = append(doc.Files, file)
	}
	if doc.Files == nil {
		doc.Files = []FileInfo{}
	}

	if viewer != "" {
		taskRows, err := q.Query(ctx, `
			SELECT t.id::text, s.kind, t.state, t.plan_due_at, COALESCE(s.is_affirmation, false)
			FROM step_tasks t
			JOIN route_steps s ON s.id = t.step_id
			WHERE t.document_id = $1::uuid AND t.assignee_user_id = $2 AND t.state = 'назначена'
		`, id, viewer)
		if err != nil {
			return Document{}, err
		}
		defer taskRows.Close()
		for taskRows.Next() {
			var task TaskInfo
			if err := taskRows.Scan(&task.ID, &task.Kind, &task.State, &task.PlanDueAt, &task.IsAffirmation); err != nil {
				return Document{}, err
			}
			doc.MyTasks = append(doc.MyTasks, task)
		}
	}
	if doc.MyTasks == nil {
		doc.MyTasks = []TaskInfo{}
	}

	routePath, err := loadRoutePath(ctx, q, doc)
	if err != nil {
		return Document{}, err
	}
	doc.RoutePath = routePath

	if err := loadDocumentExtras(ctx, q, &doc, viewer, viewerDept); err != nil {
		return Document{}, err
	}

	auditRows, err := q.Query(ctx, `
		SELECT at, user_id, action, COALESCE(from_state, ''), COALESCE(to_state, ''), COALESCE(reason, '')
		FROM audit_log
		WHERE document_id = $1::uuid
		  AND action <> 'просмотр'
		  AND NOT (action = 'файл' AND COALESCE(reason, '') LIKE 'скачивание %')
		ORDER BY at DESC
		LIMIT 30
	`, id)
	if err != nil {
		return Document{}, err
	}
	defer auditRows.Close()
	for auditRows.Next() {
		var entry AuditEntry
		if err := auditRows.Scan(&entry.At, &entry.UserID, &entry.Action, &entry.FromState, &entry.ToState, &entry.Reason); err != nil {
			return Document{}, err
		}
		doc.AuditTrail = append(doc.AuditTrail, entry)
	}
	if doc.AuditTrail == nil {
		doc.AuditTrail = []AuditEntry{}
	}

	return doc, files.Err()
}

func loadRoutePath(ctx context.Context, q querier, doc Document) ([]RouteStepView, error) {
	var routeID string
	if doc.RouteInstanceID != nil {
		routeID = *doc.RouteInstanceID
	} else {
		err := q.QueryRow(ctx, `
			SELECT r.id::text FROM routes r
			JOIN document_types t ON t.id = r.type_id
			WHERE t.code = $1 AND r.is_template = true AND r.status = 'действует'
			LIMIT 1
		`, doc.TypeCode).Scan(&routeID)
		if errors.Is(err, pgx.ErrNoRows) {
			return []RouteStepView{}, nil
		}
		if err != nil {
			return nil, err
		}
	}

	rows, err := q.Query(ctx, `
		SELECT s.id::text, COALESCE(t.id::text, ''), s.order_no, s.parallel_group, s.kind, COALESCE(s.caption, ''), s.is_blocking, s.is_mandatory, s.is_order_locked,
		       COALESCE(s.is_standard_locked, false), COALESCE(s.added_by_user, false),
		       COALESCE(s.due_days, 3), COALESCE(s.remind_days, 0), s.remind_on, s.condition_rule,
		       COALESCE(s.assignee_role, ''), COALESCE(t.assignee_user_id, COALESCE(s.assignee_user_id, '')),
		       COALESCE(t.deputy_for_user_id, ''), COALESCE(t.delegated_from_user_id, ''),
		       COALESCE(t.remark_addressed, false), t.accepted_at,
		       COALESCE(t.state, ''), t.plan_due_at, t.decided_at, COALESCE(t.comment, '')
		FROM route_steps s
		LEFT JOIN step_tasks t ON t.step_id = s.id AND t.document_id = $2::uuid AND t.state <> 'снята'
		WHERE s.route_id = $1::uuid
		ORDER BY s.order_no, s.kind, s.id
	`, routeID, doc.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var path []RouteStepView
	for rows.Next() {
		var v RouteStepView
		var remindOn *time.Time
		if err := rows.Scan(
			&v.StepID, &v.TaskID, &v.OrderNo, &v.ParallelGroup, &v.Kind, &v.Caption, &v.IsBlocking, &v.IsMandatory, &v.IsOrderLocked,
			&v.IsStandardLocked, &v.AddedByUser,
			&v.DueDays, &v.RemindDays, &remindOn, &v.ConditionRule,
			&v.AssigneeRole, &v.AssigneeUserID,
			&v.DeputyForUserID, &v.DelegatedFromUserID, &v.RemarkAddressed, &v.AcceptedAt,
			&v.TaskState, &v.PlanDueAt, &v.DecidedAt, &v.Comment,
		); err != nil {
			return nil, err
		}
		if remindOn != nil {
			v.RemindOn = remindOn.Format("2006-01-02")
		}
		switch v.TaskState {
		case "назначена", "ожидает_подтверждения":
			v.StageState = "текущий"
		case "согласовано", "подписано", "исполнено", "ознакомлен":
			v.StageState = "пройден"
		case "пропущен":
			v.StageState = "пропущен"
		case "замечания", "отклонено":
			v.StageState = "возврат_или_отказ"
		default:
			if v.ConditionRule != "" && !conditionMet(v.ConditionRule, doc) {
				v.StageState = "пропущен"
			} else {
				v.StageState = "предстоит"
			}
		}
		path = append(path, v)
	}
	if path == nil {
		path = []RouteStepView{}
	}
	for i := range path {
		if path[i].StageState != "текущий" {
			continue
		}
		for _, prev := range path {
			if prev.OrderNo < path[i].OrderNo && prev.IsBlocking && prev.StageState != "пройден" && prev.StageState != "пропущен" {
				path[i].StageState = "предстоит"
				path[i].PlanDueAt = nil
				break
			}
		}
	}
	return path, rows.Err()
}

func validFilterDay(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return fmt.Errorf("%w: дата в фильтре реестра", ErrInvalid)
	}
	return nil
}

func nullTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value
}

func nullUUID(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func (s *Store) SaveFile(ctx context.Context, actor Actor, documentID, name string, body io.Reader) (Document, error) {
	if name == "" {
		return Document{}, fmt.Errorf("%w: нет имени файла", ErrInvalid)
	}
	if strings.Contains(name, "/") || strings.Contains(name, "\\") {
		return Document{}, fmt.Errorf("%w: имя файла", ErrInvalid)
	}
	tmp, err := os.CreateTemp(s.root, "upload-*")
	if err != nil {
		return Document{}, err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(body, s.maxFile+1))
	tmp.Close()
	if err != nil {
		return Document{}, err
	}
	if written > s.maxFile {
		return Document{}, ErrTooLarge
	}
	sum := hex.EncodeToString(hasher.Sum(nil))
	key := time.Now().UTC().Format("2006/01") + "/" + sum[:2] + "/" + sum
	dest := filepath.Join(s.root, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return Document{}, err
	}
	if _, err := os.Stat(dest); err != nil {
		if err := os.Rename(tmpName, dest); err != nil {
			src, openErr := os.Open(tmpName)
			if openErr != nil {
				return Document{}, openErr
			}
			defer src.Close()
			out, createErr := os.Create(dest)
			if createErr != nil {
				return Document{}, createErr
			}
			if _, copyErr := io.Copy(out, src); copyErr != nil {
				out.Close()
				return Document{}, copyErr
			}
			out.Close()
		}
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Document{}, err
	}
	defer tx.Rollback(ctx)
	doc, err := loadDocument(ctx, tx, documentID, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return Document{}, err
	}
	if err := s.ensureRead(ctx, tx, actor, doc); err != nil {
		return Document{}, err
	}
	if doc.AuthorUserID != actor.UserID && !actor.has("admin") && (doc.BusinessDomain == HRContourDomain || (!actor.canWrite() && !actor.canEdit())) && !actor.hasContourForType(doc.BusinessDomain, ContourLevelLead, doc.TypeCode) {
		return Document{}, ErrForbidden
	}
	if doc.Status == "Отклонён" || doc.Status == "Закрыт (в деле)" {
		return Document{}, fmt.Errorf("%w: документ закрыт для файлов", ErrConflict)
	}
	if err := checkProtocolEditable(doc); err != nil {
		return Document{}, err
	}
	versionID := doc.VersionID
	if doc.RouteStarted {
		var next int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(number), 0) + 1 FROM document_versions WHERE document_id = $1::uuid`, documentID).Scan(&next); err != nil {
			return Document{}, err
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO document_versions (id, document_id, number, created_by)
			VALUES (gen_random_uuid(), $1::uuid, $2, $3) RETURNING id::text
		`, documentID, next, actor.UserID).Scan(&versionID); err != nil {
			return Document{}, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE documents SET current_version_id = $2::uuid, updated_at = now() WHERE id = $1::uuid
		`, documentID, versionID); err != nil {
			return Document{}, err
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO files (id, version_id, document_id, name, size_bytes, sha256, shard_volume, storage_key, uploaded_by)
		VALUES (gen_random_uuid(), $1::uuid, $2::uuid, $3, $4, $5, 0, $6, $7)
	`, versionID, documentID, name, written, sum, key, actor.UserID); err != nil {
		return Document{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE document_versions SET content_hash = $2 WHERE id = $1::uuid`, versionID, sum); err != nil {
		return Document{}, err
	}
	if err := auditField(ctx, tx, documentID, actor.UserID, "файл", "", name); err != nil {
		return Document{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Document{}, err
	}
	return loadDocument(ctx, s.pool, documentID, actor.UserID, actor.DepartmentCode)
}

func (s *Store) OpenFile(ctx context.Context, actor Actor, fileID string) (string, string, error) {
	var documentID, name, key string
	err := s.pool.QueryRow(ctx, `
		SELECT document_id::text, name, storage_key FROM files WHERE id = $1::uuid
	`, fileID).Scan(&documentID, &name, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	doc, err := loadDocument(ctx, s.pool, documentID, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return "", "", err
	}
	if err := s.ensureRead(ctx, s.pool, actor, doc); err != nil {
		return "", "", err
	}
	var target *FileInfo
	for i := range doc.Files {
		if doc.Files[i].ID == fileID {
			target = &doc.Files[i]
			break
		}
	}
	if target == nil {
		return "", "", ErrNotFound
	}
	if !canSeeFile(actor, doc, *target) {
		return "", "", fmt.Errorf("%w: доступ к файлу ограничен автором", ErrForbidden)
	}
	if strings.Contains(key, "..") {
		return "", "", ErrInvalid
	}
	return filepath.Join(s.root, filepath.FromSlash(key)), name, nil
}

func (s *Store) SetFileAccess(ctx context.Context, actor Actor, docID, fileID string, userIDs []string) (Document, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Document{}, err
	}
	defer tx.Rollback(ctx)
	doc, err := loadDocument(ctx, tx, docID, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return Document{}, err
	}
	if doc.OrganizationCode != actor.OrganizationCode || !canManageCardFiles(actor, doc) {
		return Document{}, ErrForbidden
	}
	var fileName string
	err = tx.QueryRow(ctx, `SELECT name FROM files WHERE id = $1::uuid AND document_id = $2::uuid`, fileID, docID).Scan(&fileName)
	if errors.Is(err, pgx.ErrNoRows) {
		return Document{}, ErrNotFound
	}
	if err != nil {
		return Document{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM file_access WHERE file_id = $1::uuid`, fileID); err != nil {
		return Document{}, err
	}
	seen := map[string]bool{}
	for _, uid := range userIDs {
		uid = strings.TrimSpace(uid)
		if uid == "" || seen[uid] {
			continue
		}
		seen[uid] = true
		if _, err := tx.Exec(ctx, `
			INSERT INTO file_access (file_id, user_id, granted_by)
			VALUES ($1::uuid, $2, $3)
		`, fileID, uid, actor.UserID); err != nil {
			return Document{}, err
		}
	}
	if err := writeAudit(ctx, tx, docID, actor.UserID, "файл", fileName, fmt.Sprintf("доступ: %d чел.", len(seen)), "настроен доступ к файлу"); err != nil {
		return Document{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Document{}, err
	}
	updated, err := loadDocument(ctx, s.pool, docID, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return Document{}, err
	}
	updated.Files = filterVisibleFiles(actor, updated)
	return updated, nil
}

func (s *Store) DeleteDocument(ctx context.Context, actor Actor, id string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	doc, err := loadDocument(ctx, tx, id, actor.UserID, actor.DepartmentCode)
	if err != nil {
		return err
	}
	if doc.OrganizationCode != actor.OrganizationCode || !actor.has("admin") {
		return ErrForbidden
	}
	switch doc.Status {
	case "Закрыт (в деле)", "Зарегистрирован", "Подписан":
		return fmt.Errorf("%w: карточку в статусе «%s» удалить нельзя", ErrConflict, doc.Status)
	}
	var exported bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM outbox_events WHERE document_id = $1::uuid)`, id).Scan(&exported); err != nil {
		return err
	}
	if exported {
		return fmt.Errorf("%w: карточка уже ушла в учёт, удалить её нельзя", ErrConflict)
	}
	var keys []string
	keyRows, err := tx.Query(ctx, `SELECT storage_key FROM files WHERE document_id = $1::uuid`, id)
	if err != nil {
		return err
	}
	for keyRows.Next() {
		var key string
		if err := keyRows.Scan(&key); err != nil {
			keyRows.Close()
			return err
		}
		if key != "" && !strings.Contains(key, "..") {
			keys = append(keys, key)
		}
	}
	keyRows.Close()
	if err := keyRows.Err(); err != nil {
		return err
	}
	statements := []string{
		`DELETE FROM due_extension_requests WHERE document_id = $1::uuid`,
		`DELETE FROM step_tasks WHERE document_id = $1::uuid`,
		`DELETE FROM document_links WHERE from_document_id = $1::uuid OR to_document_id = $1::uuid`,
		`DELETE FROM comments_reviews WHERE document_id = $1::uuid`,
		`DELETE FROM paper_movements WHERE document_id = $1::uuid`,
		`DELETE FROM document_tags WHERE document_id = $1::uuid`,
		`DELETE FROM user_bookmarks WHERE document_id = $1::uuid`,
		`DELETE FROM document_grants WHERE document_id = $1::uuid`,
		`DELETE FROM files WHERE document_id = $1::uuid`,
		`DELETE FROM document_versions WHERE document_id = $1::uuid`,
		`DELETE FROM route_steps WHERE route_id IN (SELECT id FROM routes WHERE document_id = $1::uuid)`,
		`DELETE FROM routes WHERE document_id = $1::uuid`,
		`DELETE FROM work_grids WHERE owner_kind = 'document' AND owner_id = $1::uuid`,
		`UPDATE calendar_events SET protocol_document_id = NULL WHERE protocol_document_id = $1::uuid`,
	}
	for _, statement := range statements {
		if _, err := tx.Exec(ctx, statement, id); err != nil {
			return err
		}
	}
	if err := writeAudit(ctx, tx, id, actor.UserID, "удаление", doc.Status, "", doc.Title); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM documents WHERE id = $1::uuid`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	for _, key := range keys {
		_ = os.Remove(filepath.Join(s.root, filepath.FromSlash(key)))
	}
	return nil
}
