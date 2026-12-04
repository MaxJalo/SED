package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	HRContourDomain = "кадры"
	HRDeptName      = "Служба управления персоналом"
	SafetyDeptName  = "Сектор промышленной безопасности"
	systemHRGrantBy = "system:hr-sync"
)

var SafetyTypeCodes = []string{
	"инструкция_от",
	"соут",
	"журнал_инструктажей",
	"медосмотр",
	"несчастный_случай",
}

var hrAllTypeCodes = map[string]bool{
	"приказ_прием":                   true,
	"приказ_перевод":                 true,
	"приказ_отпуск":                  true,
	"приказ_командировка":            true,
	"приказ_увольнение":              true,
	"приказ_поощрение":               true,
	"приказ_взыскание":               true,
	"приказ_отгул_выходной":          true,
	"приказ_отгул_без_сохранения":    true,
	"заявление_отпуск":               true,
	"заявление_отгул_выходной":       true,
	"заявление_отгул_без_сохранения": true,
	"заявление_увольнение":           true,
	"заявление_иное":                 true,
	"заявление_расчетный_листок":     true,
	"заявление_банк":                 true,
	"трудовой_договор":               true,
	"кадровое_допсоглашение":         true,
	"соглашение_конфиденциальность":  true,
	"стд_р":                        true,
	"воинский_учет":                true,
	"расчетный_листок":             true,
	"согласие_пдн":                 true,
	"согласие_распространение_пдн": true,
	"лист_ознакомления_лна":        true,
	"личное_дело":                  true,
	"пвтр":                         true,
	"положение_пдн":                true,
	"положение_оплата":             true,
	"штатное_расписание":           true,
	"график_отпусков":              true,
	"коллективный_договор":         true,
	"табель":                       true,
	"график_сменности":             true,
	"книга_трудовых_книжек":        true,
	"журнал_трудовых_договоров":    true,
	"инструкция_от":                true,
	"соут":                         true,
	"журнал_инструктажей":          true,
	"медосмотр":                    true,
	"несчастный_случай":            true,
}

func IsHRType(typeCode string) bool {
	return hrAllTypeCodes[typeCode]
}

func IsSafetyType(typeCode string) bool {
	return slices.Contains(SafetyTypeCodes, typeCode)
}

func IsHRPersonnelOrder(typeCode string) bool {
	switch typeCode {
	case "приказ_прием", "приказ_перевод", "приказ_отпуск",
		"приказ_командировка", "приказ_увольнение", "приказ_поощрение", "приказ_взыскание",
		"приказ_отгул_выходной", "приказ_отгул_без_сохранения":
		return true
	default:
		return false
	}
}

func IsHRRequestType(typeCode string) bool {
	switch typeCode {
	case "заявление_отпуск", "заявление_отгул_выходной", "заявление_отгул_без_сохранения",
		"заявление_увольнение", "заявление_иное",
		"заявление_расчетный_листок", "заявление_банк":
		return true
	default:
		return false
	}
}

func HROrderTypeForRequest(reqType string) string {
	switch reqType {
	case "заявление_отпуск":
		return "приказ_отпуск"
	case "заявление_отгул_выходной":
		return "приказ_отгул_выходной"
	case "заявление_отгул_без_сохранения":
		return "приказ_отгул_без_сохранения"
	case "заявление_увольнение":
		return "приказ_увольнение"
	default:
		return ""
	}
}

func IsHRGeneralAct(typeCode string) bool {
	switch typeCode {
	case "пвтр", "положение_пдн", "положение_оплата",
		"штатное_расписание", "график_отпусков", "коллективный_договор",
		"инструкция_от", "соут":
		return true
	default:
		return false
	}
}

func IsHRHireAckAct(typeCode string) bool {
	switch typeCode {
	case "пвтр", "положение_пдн", "положение_оплата",
		"коллективный_договор", "инструкция_от":
		return true
	default:
		return false
	}
}

func IsHRDeptReport(typeCode string) bool {
	return typeCode == "табель" || typeCode == "график_сменности"
}

func IsHRPersonalDoc(typeCode string) bool {
	if !IsHRType(typeCode) {
		return false
	}
	if IsHRGeneralAct(typeCode) || IsHRDeptReport(typeCode) {
		return false
	}
	switch typeCode {
	case "книга_трудовых_книжек", "журнал_трудовых_договоров", "журнал_инструктажей":
		return false
	default:
		return true
	}
}

type OrganizationProfile struct {
	OrganizationCode        string    `json:"organization_code"`
	FullName                string    `json:"full_name"`
	ShortName               string    `json:"short_name"`
	INN                     string    `json:"inn"`
	KPP                     string    `json:"kpp"`
	OGRN                    string    `json:"ogrn"`
	LegalAddress            string    `json:"legal_address"`
	ActualAddress           string    `json:"actual_address"`
	Phone                   string    `json:"phone"`
	Email                   string    `json:"email"`
	BankName                string    `json:"bank_name"`
	BIK                     string    `json:"bik"`
	SettlementAccount       string    `json:"settlement_account"`
	CorrAccount             string    `json:"corr_account"`
	DirectorPosition        string    `json:"director_position"`
	DirectorName            string    `json:"director_name"`
	DirectorUserID          string    `json:"director_user_id"`
	IncomingRegistrarUserID string    `json:"incoming_registrar_user_id"`
	AuthorityBasis          string    `json:"authority_basis"`
	UpdatedBy               string    `json:"updated_by,omitempty"`
	UpdatedAt               time.Time `json:"updated_at,omitempty"`
}

func (s *Store) GetOrganizationProfile(ctx context.Context, orgCode string) (OrganizationProfile, error) {
	return loadOrganizationProfile(ctx, s.pool, orgCode)
}

func loadOrganizationProfile(ctx context.Context, q querier, orgCode string) (OrganizationProfile, error) {
	p := OrganizationProfile{OrganizationCode: orgCode}
	err := q.QueryRow(ctx, `
		SELECT full_name, short_name, inn, kpp, ogrn,
		       legal_address, actual_address, phone, email,
		       bank_name, bik, settlement_account, corr_account,
		       director_position, director_name, director_user_id, incoming_registrar_user_id, authority_basis,
		       updated_by, updated_at
		FROM organization_profiles
		WHERE organization_code = $1
	`, orgCode).Scan(
		&p.FullName, &p.ShortName, &p.INN, &p.KPP, &p.OGRN,
		&p.LegalAddress, &p.ActualAddress, &p.Phone, &p.Email,
		&p.BankName, &p.BIK, &p.SettlementAccount, &p.CorrAccount,
		&p.DirectorPosition, &p.DirectorName, &p.DirectorUserID, &p.IncomingRegistrarUserID, &p.AuthorityBasis,
		&p.UpdatedBy, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, nil
	}
	return p, err
}

func validateDigits(value string, lengths []int, label string) error {
	v := strings.TrimSpace(value)
	if v == "" {
		return nil
	}
	if !slices.Contains(lengths, len(v)) {
		return fmt.Errorf("%w: %s должен содержать %v цифр", ErrInvalid, label, lengths)
	}
	for i := 0; i < len(v); i++ {
		if v[i] < '0' || v[i] > '9' {
			return fmt.Errorf("%w: %s должен содержать только цифры", ErrInvalid, label)
		}
	}
	return nil
}

func (s *Store) SaveOrganizationProfile(ctx context.Context, actor Actor, in OrganizationProfile) (OrganizationProfile, error) {
	if !actor.has("admin") {
		return OrganizationProfile{}, ErrForbidden
	}
	if err := validateDigits(in.INN, []int{10, 12}, "ИНН"); err != nil {
		return OrganizationProfile{}, err
	}
	if err := validateDigits(in.KPP, []int{9}, "КПП"); err != nil {
		return OrganizationProfile{}, err
	}
	if err := validateDigits(in.OGRN, []int{13, 15}, "ОГРН"); err != nil {
		return OrganizationProfile{}, err
	}
	if err := validateDigits(in.BIK, []int{9}, "БИК"); err != nil {
		return OrganizationProfile{}, err
	}
	if err := validateDigits(in.SettlementAccount, []int{20}, "Расчётный счёт"); err != nil {
		return OrganizationProfile{}, err
	}
	if err := validateDigits(in.CorrAccount, []int{20}, "Корреспондентский счёт"); err != nil {
		return OrganizationProfile{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return OrganizationProfile{}, err
	}
	defer tx.Rollback(ctx)

	prev, err := loadOrganizationProfile(ctx, tx, actor.OrganizationCode)
	if err != nil {
		return OrganizationProfile{}, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO organization_profiles (
			organization_code, full_name, short_name, inn, kpp, ogrn,
			legal_address, actual_address, phone, email,
			bank_name, bik, settlement_account, corr_account,
			director_position, director_name, director_user_id, incoming_registrar_user_id, authority_basis,
			updated_by, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10,
			$11, $12, $13, $14,
			$15, $16, $17, $18, $19,
			$20, now()
		)
		ON CONFLICT (organization_code) DO UPDATE SET
			full_name = EXCLUDED.full_name,
			short_name = EXCLUDED.short_name,
			inn = EXCLUDED.inn,
			kpp = EXCLUDED.kpp,
			ogrn = EXCLUDED.ogrn,
			legal_address = EXCLUDED.legal_address,
			actual_address = EXCLUDED.actual_address,
			phone = EXCLUDED.phone,
			email = EXCLUDED.email,
			bank_name = EXCLUDED.bank_name,
			bik = EXCLUDED.bik,
			settlement_account = EXCLUDED.settlement_account,
			corr_account = EXCLUDED.corr_account,
			director_position = EXCLUDED.director_position,
			director_name = EXCLUDED.director_name,
			director_user_id = EXCLUDED.director_user_id,
			incoming_registrar_user_id = EXCLUDED.incoming_registrar_user_id,
			authority_basis = EXCLUDED.authority_basis,
			updated_by = EXCLUDED.updated_by,
			updated_at = now()
	`, actor.OrganizationCode,
		strings.TrimSpace(in.FullName), strings.TrimSpace(in.ShortName), strings.TrimSpace(in.INN),
		strings.TrimSpace(in.KPP), strings.TrimSpace(in.OGRN), strings.TrimSpace(in.LegalAddress),
		strings.TrimSpace(in.ActualAddress), strings.TrimSpace(in.Phone), strings.TrimSpace(in.Email),
		strings.TrimSpace(in.BankName), strings.TrimSpace(in.BIK), strings.TrimSpace(in.SettlementAccount),
		strings.TrimSpace(in.CorrAccount), strings.TrimSpace(in.DirectorPosition), strings.TrimSpace(in.DirectorName),
		strings.TrimSpace(in.DirectorUserID), strings.TrimSpace(in.IncomingRegistrarUserID), strings.TrimSpace(in.AuthorityBasis), actor.UserID)
	if err != nil {
		return OrganizationProfile{}, err
	}
	prevJSON, _ := json.Marshal(prev)
	nextProfile, err := loadOrganizationProfile(ctx, tx, actor.OrganizationCode)
	if err != nil {
		return OrganizationProfile{}, err
	}
	nextJSON, _ := json.Marshal(nextProfile)
	if _, err := tx.Exec(ctx, `
		INSERT INTO audit_log (id, document_id, user_id, action, from_state, to_state, reason)
		VALUES (gen_random_uuid(), NULL, $1, 'реквизиты_предприятия', $2, $3, $4)
	`, actor.UserID, string(prevJSON), string(nextJSON), actor.OrganizationCode); err != nil {
		return OrganizationProfile{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return OrganizationProfile{}, err
	}
	return nextProfile, nil
}

func (s *Store) SyncDepartmentContourGrants(ctx context.Context, userID, orgCode, deptName string) error {
	deptName = strings.TrimSpace(deptName)
	wantGrant := false
	wantTypes := []string{}
	switch deptName {
	case HRDeptName:
		wantGrant = true
	case SafetyDeptName:
		wantGrant = true
		wantTypes = append([]string{}, SafetyTypeCodes...)
	}

	var curLevel, curBy string
	var curTypes []string
	err := s.pool.QueryRow(ctx, `
		SELECT access_level, granted_by, COALESCE(type_codes, '{}')
		FROM contour_grants
		WHERE user_id = $1 AND organization_code = $2 AND business_domain = $3
	`, userID, orgCode, HRContourDomain).Scan(&curLevel, &curBy, &curTypes)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	exists := !errors.Is(err, pgx.ErrNoRows)

	if exists && curBy != systemHRGrantBy {
		// Ручное право (например, manage от администратора) не перезаписывается.
		return nil
	}
	if !wantGrant {
		if exists && curBy == systemHRGrantBy {
			_, err = s.pool.Exec(ctx, `
				DELETE FROM contour_grants
				WHERE user_id = $1 AND organization_code = $2 AND business_domain = $3 AND granted_by = $4
			`, userID, orgCode, HRContourDomain, systemHRGrantBy)
			return err
		}
		return nil
	}
	if exists && curLevel == ContourLevelLead && slices.Equal(curTypes, wantTypes) {
		return nil
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO contour_grants (id, user_id, organization_code, business_domain, access_level, granted_by, type_codes)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id, organization_code, business_domain)
		DO UPDATE SET access_level = EXCLUDED.access_level,
		              granted_by = EXCLUDED.granted_by,
		              type_codes = EXCLUDED.type_codes,
		              updated_at = now()
		WHERE contour_grants.granted_by = $5
	`, userID, orgCode, HRContourDomain, ContourLevelLead, systemHRGrantBy, wantTypes)
	return err
}

func (a Actor) MaintainsPersonalFiles() bool {
	return a.has("admin") || a.hasContour(HRContourDomain, ContourLevelLead)
}

func (s *Store) EnsurePersonalFiles(ctx context.Context, actor Actor, people []Colleague) (int, error) {
	if actor.UserID == "" || actor.OrganizationCode == "" {
		return 0, nil
	}
	if !actor.has("admin") && !actor.hasContour(HRContourDomain, ContourLevelLead) {
		return 0, nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var typeID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM document_types WHERE code = 'личное_дело'`).Scan(&typeID); err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, `
		SELECT d.addressee_user_id
		FROM documents d
		JOIN document_types t ON t.id = d.type_id
		WHERE d.organization_code = $1 AND t.code = 'личное_дело' AND d.status <> 'Отклонён'
	`, actor.OrganizationCode)
	if err != nil {
		return 0, err
	}
	have := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		have[id] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	profile, err := loadOrganizationProfile(ctx, tx, actor.OrganizationCode)
	if err != nil {
		return 0, err
	}
	snap, _ := json.Marshal(profile)
	created := 0
	for _, person := range people {
		if person.UserID == "" || person.OrganizationCode != actor.OrganizationCode || have[person.UserID] {
			continue
		}
		name := strings.TrimSpace(person.FullName)
		if name == "" {
			name = person.UserID
		}
		body := strings.TrimSpace(strings.TrimSpace(person.Position) + " · " + strings.TrimSpace(person.DepartmentName))
		var docID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO documents (
				id, type_id, subtype_code, business_domain, organization_code, status, importance,
				title, body, addressee_user_id, addressee_department_code, author_user_id, org_snapshot
			) VALUES (
				gen_random_uuid(), $1::uuid, '', $2, $3, 'Черновик', 'обычная',
				$4, $5, $6, $7, $8, $9
			) RETURNING id::text
		`, typeID, HRContourDomain, actor.OrganizationCode,
			"Личное дело: "+name, body, person.UserID, person.DepartmentCode, actor.UserID, nullableJSONB(snap),
		).Scan(&docID); err != nil {
			return created, err
		}
		var versionID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO document_versions (id, document_id, number, created_by)
			VALUES (gen_random_uuid(), $1::uuid, 1, $2) RETURNING id::text
		`, docID, actor.UserID).Scan(&versionID); err != nil {
			return created, err
		}
		if _, err := tx.Exec(ctx, `UPDATE documents SET current_version_id = $2::uuid WHERE id = $1::uuid`, docID, versionID); err != nil {
			return created, err
		}
		if _, _, err := assignTypeNumber(ctx, tx, docID, actor.OrganizationCode, "личное_дело", ""); err != nil {
			return created, err
		}
		have[person.UserID] = true
		created++
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return created, nil
}

func ensurePersonalFileAndLink(ctx context.Context, tx pgx.Tx, actor Actor, docID, typeCode, addresseeUserID string, colleagues []Colleague, orgSnap *OrganizationProfile) error {
	if typeCode == "личное_дело" || !IsHRPersonalDoc(typeCode) || strings.TrimSpace(addresseeUserID) == "" {
		return nil
	}
	var fileDocID string
	err := tx.QueryRow(ctx, `
		SELECT d.id::text
		FROM documents d
		JOIN document_types t ON t.id = d.type_id
		WHERE d.organization_code = $1
		  AND t.code = 'личное_дело'
		  AND d.addressee_user_id = $2
		  AND d.status <> 'Отклонён'
		ORDER BY d.created_at ASC
		LIMIT 1
	`, actor.OrganizationCode, addresseeUserID).Scan(&fileDocID)
	if errors.Is(err, pgx.ErrNoRows) {
		var fileTypeID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM document_types WHERE code = 'личное_дело'`).Scan(&fileTypeID); err != nil {
			return err
		}
		personName := addresseeUserID
		for _, c := range colleagues {
			if c.UserID == addresseeUserID && strings.TrimSpace(c.FullName) != "" {
				personName = c.FullName
				break
			}
		}
		var snapBytes []byte
		if orgSnap != nil {
			snapBytes, _ = json.Marshal(orgSnap)
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO documents (
				id, type_id, subtype_code, business_domain, organization_code, status, importance,
				title, body, addressee_user_id, author_user_id, org_snapshot
			) VALUES (
				gen_random_uuid(), $1::uuid, '', $2, $3, 'Черновик', 'обычная',
				$4, $5, $6, $7, $8
			) RETURNING id::text
		`, fileTypeID, HRContourDomain, actor.OrganizationCode,
			"Личное дело: "+personName, "Личное дело сотрудника "+personName, addresseeUserID, actor.UserID, nullableJSONB(snapBytes)).Scan(&fileDocID); err != nil {
			return err
		}
		var fileVerID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO document_versions (id, document_id, number, created_by)
			VALUES (gen_random_uuid(), $1::uuid, 1, $2) RETURNING id::text
		`, fileDocID, actor.UserID).Scan(&fileVerID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE documents SET current_version_id = $2::uuid WHERE id = $1::uuid`, fileDocID, fileVerID); err != nil {
			return err
		}
		if err := writeAudit(ctx, tx, fileDocID, actor.UserID, "создание", "", "Черновик", "Автоматическое создание личного дела"); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO document_links (id, from_document_id, to_document_id, link_type, created_by)
		VALUES (gen_random_uuid(), $1::uuid, $2::uuid, 'приложение', $3)
		ON CONFLICT (from_document_id, to_document_id, link_type) DO NOTHING
	`, fileDocID, docID, actor.UserID); err != nil {
		return err
	}
	return nil
}

func nullableJSONB(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	return string(raw)
}

func resolveHRDepartmentAckAssignees(doc Document, colleagues []Colleague) []string {
	depts := doc.TargetDepartments
	if len(depts) == 0 && strings.TrimSpace(doc.AddresseeDepartment) != "" {
		depts = []string{strings.TrimSpace(doc.AddresseeDepartment)}
	}
	if len(depts) == 0 {
		return nil
	}
	deptSet := map[string]bool{}
	for _, d := range depts {
		if t := strings.TrimSpace(d); t != "" {
			deptSet[t] = true
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, c := range colleagues {
		if c.OrganizationCode != doc.OrganizationCode {
			continue
		}
		if deptSet[c.DepartmentCode] || deptSet[c.DepartmentName] {
			if !seen[c.UserID] {
				seen[c.UserID] = true
				out = append(out, c.UserID)
			}
		}
	}
	return out
}

func assignHireOnboardingAcks(ctx context.Context, tx pgx.Tx, doc Document) ([]Effect, error) {
	if doc.TypeCode != "приказ_прием" || strings.TrimSpace(doc.AddresseeUserID) == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `
		SELECT d.id::text, d.version_id_cur.id::text, d.title, rs.id::text
		FROM documents d
		JOIN document_types t ON t.id = d.type_id
		JOIN LATERAL (
			SELECT id FROM document_versions WHERE document_id = d.id ORDER BY number DESC LIMIT 1
		) version_id_cur ON true
		JOIN routes r ON r.id = d.route_instance_id
		JOIN route_steps rs ON rs.route_id = r.id AND rs.kind = 'acknowledgment'
		WHERE d.organization_code = $1
		  AND d.business_domain = $2
		  AND t.code = ANY($3::text[])
		  AND d.status IN ('Подписан', 'Зарегистрирован', 'На исполнении', 'Исполнен', 'Закрыт (в деле)')
		  AND NOT EXISTS (
		    SELECT 1 FROM step_tasks st
		    WHERE st.document_id = d.id AND st.assignee_user_id = $4 AND st.step_id = rs.id
		  )
	`, doc.OrganizationCode, HRContourDomain, []string{"пвтр", "положение_пдн", "положение_оплата", "коллективный_договор", "инструкция_от"}, doc.AddresseeUserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type target struct {
		docID, verID, title, stepID string
	}
	var targets []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.docID, &t.verID, &t.title, &t.stepID); err != nil {
			return nil, err
		}
		targets = append(targets, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var effects []Effect
	now := time.Now().UTC()
	for _, t := range targets {
		var taskID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO step_tasks (id, step_id, document_id, version_id, assignee_user_id, state, started_at, plan_due_at)
			VALUES (gen_random_uuid(), $1::uuid, $2::uuid, $3::uuid, $4, 'назначена', $5, NULL)
			RETURNING id::text
		`, t.stepID, t.docID, t.verID, doc.AddresseeUserID, now).Scan(&taskID); err != nil {
			return nil, err
		}
		effects = append(effects, Effect{
			Kind:       "notification",
			DocumentID: t.docID,
			TaskID:     taskID,
			AssigneeID: doc.AddresseeUserID,
			Title:      "Ознакомление при приёме: " + t.title,
		})
	}
	return effects, nil
}

func FindHRHead(colleagues []Colleague) string {
	var deptCode string
	var fallbackManager, fallbackMember string
	for _, c := range colleagues {
		if strings.TrimSpace(c.DepartmentName) != HRDeptName {
			continue
		}
		if deptCode == "" && strings.TrimSpace(c.DepartmentCode) != "" {
			deptCode = strings.TrimSpace(c.DepartmentCode)
		}
		if fallbackManager == "" && slices.Contains(c.Roles, "manager") {
			fallbackManager = c.UserID
		}
		if fallbackMember == "" {
			fallbackMember = c.UserID
		}
	}
	if deptCode != "" {
		if head := DepartmentHead(colleagues, deptCode); head != "" {
			return head
		}
	}
	if fallbackManager != "" {
		return fallbackManager
	}
	return fallbackMember
}

func (s *Store) CreateOrderFromRequest(ctx context.Context, actor Actor, requestDocID, orderTypeCode, idemKey string, colleagues []Colleague) (Document, error) {
	if !actor.has("admin") && !actor.hasContour(HRContourDomain, ContourLevelLead) {
		return Document{}, fmt.Errorf("%w: выпускать кадровые приказы может только ведущий кадрового контура", ErrForbidden)
	}
	reqDoc, err := s.GetDocument(ctx, actor, requestDocID)
	if err != nil {
		return Document{}, err
	}
	if reqDoc.OrganizationCode != actor.OrganizationCode {
		return Document{}, ErrForbidden
	}
	if !IsHRRequestType(reqDoc.TypeCode) {
		return Document{}, fmt.Errorf("%w: документ не является кадровым заявлением", ErrInvalid)
	}
	var approved bool
	if err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM step_tasks st
			JOIN route_steps rs ON rs.id = st.step_id
			WHERE st.document_id = $1::uuid AND rs.kind = 'approval' AND st.state = 'исполнено'
		)
	`, reqDoc.ID).Scan(&approved); err != nil {
		return Document{}, err
	}
	if !approved || reqDoc.Status == "Отклонён" || reqDoc.Status == "Исполнен" || reqDoc.Status == "Закрыт (в деле)" {
		return Document{}, fmt.Errorf("%w: приказ можно создать только по согласованному активному заявлению", ErrConflict)
	}

	targetType := HROrderTypeForRequest(reqDoc.TypeCode)
	if targetType == "" {
		targetType = strings.TrimSpace(orderTypeCode)
		if !IsHRPersonnelOrder(targetType) {
			return Document{}, fmt.Errorf("%w: выберите вид кадрового приказа", ErrInvalid)
		}
	}
	var orderTypeName string
	if err := s.pool.QueryRow(ctx, `SELECT name FROM document_types WHERE code = $1`, targetType).Scan(&orderTypeName); err != nil {
		return Document{}, fmt.Errorf("%w: неизвестный вид приказа", ErrInvalid)
	}
	empName := reqDoc.AddresseeUserID
	for _, c := range colleagues {
		if c.UserID == reqDoc.AddresseeUserID && strings.TrimSpace(c.FullName) != "" {
			empName = c.FullName
			break
		}
	}
	title := fmt.Sprintf("%s — %s", orderTypeName, empName)
	in := CreateInput{
		TypeCode:            targetType,
		BusinessDomain:      HRContourDomain,
		Title:               title,
		Body:                reqDoc.Body,
		Importance:          reqDoc.Importance,
		AddresseeUserID:     reqDoc.AddresseeUserID,
		AddresseeDepartment: reqDoc.AddresseeDepartment,
		PeriodStart:         deref(reqDoc.PeriodStart),
		PeriodEnd:           deref(reqDoc.PeriodEnd),
		SourceLink: &SourceLinkInput{
			FromDocumentID: reqDoc.ID,
			LinkType:       "основание",
		},
	}
	raw, _, err := s.CreateDocument(ctx, actor, idemKey, "", in, colleagues)
	if err != nil {
		return Document{}, err
	}
	var created Document
	if err := json.Unmarshal(raw, &created); err != nil {
		return Document{}, err
	}
	return created, nil
}

func completeLinkedHRRequests(ctx context.Context, tx pgx.Tx, actor Actor, orderDoc Document) ([]Effect, error) {
	rows, err := tx.Query(ctx, `
		SELECT d.id::text, d.title, d.status, d.author_user_id, d.route_instance_id::text
		FROM document_links l
		JOIN documents d ON d.id = l.from_document_id
		JOIN document_types t ON t.id = d.type_id
		WHERE l.to_document_id = $1::uuid
		  AND l.link_type = 'основание'
		  AND t.code = ANY($2::text[])
		  AND d.status NOT IN ('Исполнен', 'Отклонён', 'Закрыт (в деле)')
	`, orderDoc.ID, []string{"заявление_отпуск", "заявление_отгул_выходной", "заявление_отгул_без_сохранения", "заявление_увольнение", "заявление_иное", "заявление_расчетный_листок", "заявление_банк"})
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type reqRow struct {
		id, title, status, authorID string
		routeID                     *string
	}
	var items []reqRow
	for rows.Next() {
		var r reqRow
		if err := rows.Scan(&r.id, &r.title, &r.status, &r.authorID, &r.routeID); err != nil {
			return nil, err
		}
		items = append(items, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var effects []Effect
	orderLabel := strings.TrimSpace(orderDoc.Title)
	if orderDoc.RegNumber != nil && strings.TrimSpace(*orderDoc.RegNumber) != "" {
		orderLabel = strings.TrimSpace(*orderDoc.RegNumber) + " — " + orderLabel
	}
	comment := "Исполнено по приказу: " + orderLabel
	for _, r := range items {
		if _, err := tx.Exec(ctx, `
			UPDATE documents
			SET status = 'Исполнен', completed_by_author_at = COALESCE(completed_by_author_at, now()), updated_at = now()
			WHERE id = $1::uuid
		`, r.id); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE step_tasks
			SET state = 'исполнено', decided_at = now(), comment = CASE WHEN comment = '' THEN $2 ELSE comment END
			WHERE document_id = $1::uuid AND state IN ('назначена', 'ожидает_подтверждения')
		`, r.id, comment); err != nil {
			return nil, err
		}
		if r.routeID != nil && *r.routeID != "" {
			if _, err := tx.Exec(ctx, `UPDATE routes SET status = 'завершён' WHERE id = $1::uuid`, *r.routeID); err != nil {
				return nil, err
			}
		}
		if err := writeAudit(ctx, tx, r.id, actor.UserID, "переход", r.status, "Исполнен", comment); err != nil {
			return nil, err
		}
		effects = append(effects, Effect{
			Kind:       "notification",
			DocumentID: r.id,
			AssigneeID: r.authorID,
			Title:      "Заявление исполнено: " + r.title,
		})
	}
	return effects, nil
}

type HRPerson struct {
	UserID         string   `json:"user_id"`
	FullName       string   `json:"full_name"`
	Position       string   `json:"position"`
	DepartmentCode string   `json:"department_code"`
	DepartmentName string   `json:"department_name"`
	ManagerID      string   `json:"manager_id"`
	Roles          []string `json:"roles"`
	DocumentID     string   `json:"personal_file_id,omitempty"`
	RegNumber      string   `json:"reg_number,omitempty"`
}

type HRPersonInput struct {
	FullName       string `json:"full_name"`
	Position       string `json:"position"`
	DepartmentCode string `json:"department_code"`
	DepartmentName string `json:"department_name"`
	ManagerUserID  string `json:"manager_user_id"`
}

func hrIntakeRoles() []string {
	return []string{"author", "executor"}
}

func validateHRPersonInput(in HRPersonInput) error {
	if strings.TrimSpace(in.FullName) == "" {
		return fmt.Errorf("%w: укажите ФИО", ErrInvalid)
	}
	if strings.TrimSpace(in.Position) == "" {
		return fmt.Errorf("%w: укажите должность", ErrInvalid)
	}
	if strings.TrimSpace(in.DepartmentCode) == "" || strings.TrimSpace(in.DepartmentName) == "" {
		return fmt.Errorf("%w: укажите отдел", ErrInvalid)
	}
	if strings.TrimSpace(in.ManagerUserID) == "" {
		return fmt.Errorf("%w: укажите руководителя", ErrInvalid)
	}
	return nil
}

func (s *Store) ListHRPeople(ctx context.Context, actor Actor) ([]HRPerson, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT p.id::text, p.full_name, p.position, p.department_code, p.department_name,
		       p.manager_user_id, p.roles, COALESCE(p.document_id::text, ''), COALESCE(d.reg_number, '')
		FROM hr_people p
		LEFT JOIN documents d ON d.id = p.document_id
		WHERE p.organization_code = $1
		ORDER BY p.full_name, p.id
	`, actor.OrganizationCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HRPerson
	for rows.Next() {
		var item HRPerson
		if err := rows.Scan(&item.UserID, &item.FullName, &item.Position, &item.DepartmentCode, &item.DepartmentName, &item.ManagerID, &item.Roles, &item.DocumentID, &item.RegNumber); err != nil {
			return nil, err
		}
		if len(item.Roles) == 0 {
			item.Roles = hrIntakeRoles()
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) CreateHRPerson(ctx context.Context, actor Actor, idemKey, bodyHash string, in HRPersonInput, colleagues []Colleague) (HRPerson, error) {
	if !actor.has("admin") && !actor.hasContour(HRContourDomain, ContourLevelLead) {
		return HRPerson{}, ErrForbidden
	}
	if err := validateHRPersonInput(in); err != nil {
		return HRPerson{}, err
	}
	if cached, code, ok, err := s.loadIdempotency(ctx, actor.UserID, idemKey, bodyHash); err != nil || ok {
		if err != nil {
			return HRPerson{}, err
		}
		var person HRPerson
		if code >= 400 {
			return HRPerson{}, fmt.Errorf("%w: %s", ErrInvalid, string(cached))
		}
		if err := json.Unmarshal(cached, &person); err != nil {
			return HRPerson{}, err
		}
		return person, nil
	}
	managerID := strings.TrimSpace(in.ManagerUserID)
	knownManager := false
	for _, person := range colleagues {
		if person.UserID == managerID && person.OrganizationCode == actor.OrganizationCode {
			knownManager = true
			break
		}
	}
	if !knownManager {
		var exists bool
		if err := s.pool.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM hr_people WHERE id::text = $1 AND organization_code = $2)
		`, managerID, actor.OrganizationCode).Scan(&exists); err != nil {
			return HRPerson{}, err
		}
		knownManager = exists
	}
	if !knownManager {
		return HRPerson{}, fmt.Errorf("%w: руководитель не найден в юрлице", ErrInvalid)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return HRPerson{}, err
	}
	defer tx.Rollback(ctx)
	var typeID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM document_types WHERE code = 'личное_дело'`).Scan(&typeID); err != nil {
		return HRPerson{}, err
	}
	profile, err := loadOrganizationProfile(ctx, tx, actor.OrganizationCode)
	if err != nil {
		return HRPerson{}, err
	}
	snap, _ := json.Marshal(profile)
	var personID, docID string
	fullName := strings.TrimSpace(in.FullName)
	position := strings.TrimSpace(in.Position)
	deptCode := strings.TrimSpace(in.DepartmentCode)
	deptName := strings.TrimSpace(in.DepartmentName)
	if err := tx.QueryRow(ctx, `
		INSERT INTO hr_people (
			id, organization_code, full_name, position, department_code, department_name,
			manager_user_id, roles, created_by
		) VALUES (
			gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8
		) RETURNING id::text
	`, actor.OrganizationCode, fullName, position, deptCode, deptName, managerID, hrIntakeRoles(), actor.UserID).Scan(&personID); err != nil {
		return HRPerson{}, err
	}
	body := strings.TrimSpace(position + " · " + deptName)
	if err := tx.QueryRow(ctx, `
		INSERT INTO documents (
			id, type_id, subtype_code, business_domain, organization_code, status, importance,
			title, body, addressee_user_id, addressee_department_code, author_user_id, org_snapshot
		) VALUES (
			gen_random_uuid(), $1::uuid, '', $2, $3, 'Черновик', 'обычная',
			$4, $5, $6, $7, $8, $9
		) RETURNING id::text
	`, typeID, HRContourDomain, actor.OrganizationCode,
		"Личное дело: "+fullName, body, personID, deptCode, actor.UserID, nullableJSONB(snap),
	).Scan(&docID); err != nil {
		return HRPerson{}, err
	}
	var versionID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO document_versions (id, document_id, number, created_by)
		VALUES (gen_random_uuid(), $1::uuid, 1, $2) RETURNING id::text
	`, docID, actor.UserID).Scan(&versionID); err != nil {
		return HRPerson{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET current_version_id = $2::uuid WHERE id = $1::uuid`, docID, versionID); err != nil {
		return HRPerson{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE hr_people SET document_id = $2::uuid WHERE id = $1::uuid`, personID, docID); err != nil {
		return HRPerson{}, err
	}
	number, _, err := assignTypeNumber(ctx, tx, docID, actor.OrganizationCode, "личное_дело", "")
	if err != nil {
		return HRPerson{}, err
	}
	if err := writeAudit(ctx, tx, docID, actor.UserID, "создание", "", "Черновик", "заведён сотрудник "+fullName+" с правами автор и исполнитель"); err != nil {
		return HRPerson{}, err
	}
	person := HRPerson{
		UserID: personID, FullName: fullName, Position: position,
		DepartmentCode: deptCode, DepartmentName: deptName, ManagerID: managerID,
		Roles: hrIntakeRoles(), DocumentID: docID, RegNumber: number,
	}
	payload, _ := json.Marshal(person)
	if err := insertIdempotency(ctx, tx, actor.UserID, idemKey, bodyHash, 201, payload); err != nil {
		return HRPerson{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return HRPerson{}, err
	}
	return person, nil
}
