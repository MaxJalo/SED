package store

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func TestConfidentialityAccessMatrix(t *testing.T) {
	confDoc := Document{
		ID:               "22222222-2222-4222-8222-222222222222",
		OrganizationCode: "ORG-01",
		BusinessDomain:   "общий",
		AuthorUserID:     "u-author",
		AddresseeUserID:  "u-addr",
		IsConfidential:   true,
	}

	// Author, addressee, and admin CAN open confidential document by role.
	for _, tc := range []struct {
		name  string
		actor Actor
		want  bool
	}{
		{"author", Actor{UserID: "u-author", OrganizationCode: "ORG-01", Roles: []string{"author"}}, true},
		{"addressee", Actor{UserID: "u-addr", OrganizationCode: "ORG-01", Roles: []string{"executor"}}, true},
		{"admin", Actor{UserID: "u-admin", OrganizationCode: "ORG-01", Roles: []string{"admin"}}, true},
		{"clerk_blocked", Actor{UserID: "u-clerk", OrganizationCode: "ORG-01", Roles: []string{"clerk", "edit", "read"}}, false},
		{"controller_blocked", Actor{UserID: "u-ctrl", OrganizationCode: "ORG-01", Roles: []string{"controller", "read"}}, false},
		{"manager_blocked", Actor{UserID: "u-mgr", OrganizationCode: "ORG-01", Roles: []string{"manager"}}, false},
		{"contour_cards_blocked", Actor{UserID: "u-lead", OrganizationCode: "ORG-01", Roles: []string{"author"}, ContourLevels: map[string]string{"общий": ContourLevelManage}}, false},
		{"other_org_admin_blocked", Actor{UserID: "u-admin", OrganizationCode: "ORG-02", Roles: []string{"admin"}}, false},
	} {
		if got := openByRole(tc.actor, confDoc); got != tc.want {
			t.Fatalf("%s: openByRole got %v, want %v", tc.name, got, tc.want)
		}
	}

	// Non-confidential doc remains accessible to clerk/controller/manager.
	pubDoc := confDoc
	pubDoc.IsConfidential = false
	if !openByRole(Actor{UserID: "u-clerk", OrganizationCode: "ORG-01", Roles: []string{"clerk"}}, pubDoc) {
		t.Fatal("non-confidential doc should remain open to clerk")
	}
}

func TestMandatoryDirectionAssistantCannotBeDeleted(t *testing.T) {
	existing := []existingStepMeta{
		{ID: "s-mgr", OrderNo: 1, Kind: "approval", Mandatory: false, OrderLocked: false},
		{ID: "s-asst", OrderNo: 2, Kind: "approval", Mandatory: true, OrderLocked: false},
		{ID: "s-dir", OrderNo: 3, Kind: "approval", Mandatory: false, OrderLocked: false},
		{ID: "s-sign", OrderNo: 4, Kind: "signing", Mandatory: true, OrderLocked: true},
	}

	// Removing mandatory assistant step s-asst must fail with ErrConflict.
	err := validateRouteStepsEdit(existing, []RouteStepEditInput{
		{StepID: "s-mgr", OrderNo: 1, Kind: "approval", DueDays: 2},
		{StepID: "s-dir", OrderNo: 2, Kind: "approval", DueDays: 2},
		{StepID: "s-sign", OrderNo: 4, Kind: "signing", DueDays: 2},
	})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict when deleting mandatory direction assistant, got %v", err)
	}

	// Keeping mandatory assistant step succeeds.
	err = validateRouteStepsEdit(existing, []RouteStepEditInput{
		{StepID: "s-mgr", OrderNo: 1, Kind: "approval", DueDays: 2},
		{StepID: "s-asst", OrderNo: 2, Kind: "approval", Caption: DirectionAssistantCaption, DueDays: 2},
		{StepID: "s-dir", OrderNo: 3, Kind: "approval", Caption: DirectionDirectorCaption, DueDays: 2},
		{StepID: "s-sign", OrderNo: 4, Kind: "signing", DueDays: 2},
	})
	if err != nil {
		t.Fatalf("expected keeping mandatory direction assistant to succeed, got %v", err)
	}
}

func TestUniversalCardPrintHTMLAndDocxForAbsentAndProtocolTypes(t *testing.T) {
	reg := "НПО-ВХ-0042/26"
	extDate := "2026-11-20"
	validUntil := "2027-12-31"
	decided := time.Date(2026, 11, 25, 14, 30, 0, 0, time.UTC)

	// Type "входящий" has PrintAbsent in PrintFormFor, yet universal Card Print MUST work!
	if PrintFormFor("входящий").Status != PrintAbsent {
		t.Fatal("expected входящий to have PrintAbsent form")
	}

	doc := Document{
		ID:                 "33333333-3333-4333-8333-333333333333",
		TypeCode:           "входящий",
		TypeName:           "Входящий документ",
		BusinessDomain:     "общий",
		Title:              "Претензионное письмо по поставке узлов",
		Body:               "Просим рассмотреть рекламацию по партии №17.",
		Status:             "На исполнении",
		Importance:         "повышенная",
		OrganizationCode:   "ORG-01",
		AuthorUserID:       "u-clerk",
		AddresseeUserID:    "u-dir",
		DirectionCode:      "коммерческий",
		DirectionName:      "Коммерческий директор",
		IsConfidential:     true,
		IsClaim:            true,
		CounterpartyName:   "ООО «ТехноПром»",
		CounterpartyINN:    "7707083893",
		ExternalNumber:     "ИСХ-901",
		ExternalDate:       &extDate,
		DeliveryChannel:    "ЭДО",
		TopicText:          "Претензия по качеству",
		ValidUntil:         &validUntil,
		RegNumber:          &reg,
		CreatedAt:          decided,
		OrgSnapshot:        &OrganizationProfile{ShortName: "ООО НПО «Организация»"},
		RoutePath: []RouteStepView{
			{
				OrderNo:        1,
				Kind:           "approval",
				Caption:        DirectionAssistantCaption,
				AssigneeUserID: "u-asst",
				StageState:     "пройден",
				TaskState:      "согласовано",
				DecidedAt:      &decided,
				Comment:        "Проверено по комплекту",
			},
			{
				OrderNo:        2,
				Kind:           "execution",
				AssigneeUserID: "u-exec",
				StageState:     "текущий",
				TaskState:      "назначена",
			},
		},
	}
	names := map[string]string{
		"u-clerk": "Секретарёва О.В. (канцелярия)",
		"u-dir":   "Драгун Е.И. (коммерческий директор)",
		"u-asst":  "Помощникова А.А. (помощник)",
		"u-exec":  "Исполнителев И.И. (инженер)",
	}

	htmlBytes := RenderCardPrintHTML(doc, names)
	htmlText := string(htmlBytes)
	for _, want := range []string{
		"КАРТОЧКА ДОКУМЕНТА",
		"ООО НПО «Организация»",
		"НПО-ВХ-0042/26",
		"Конфиденциальный",
		"ПРЕТЕНЗИЯ",
		"Коммерческий директор",
		"ИСХ-901",
		"ЭДО",
		"Претензия по качеству",
		"Помощник по направлению",
		"✓ Согласовано",
		"Проверено по комплекту",
	} {
		if !strings.Contains(htmlText, want) {
			t.Fatalf("card print HTML missing %q", want)
		}
	}

	docxBytes := RenderCardPrintDocx(doc, names)
	zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		t.Fatalf("invalid card print docx zip: %v", err)
	}
	var docXML string
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			docXML = string(b)
		}
	}
	for _, want := range []string{"КАРТОЧКА ДОКУМЕНТА", "Конфиденциальный", "Помощникова А.А.", "✓ Согласовано"} {
		if !strings.Contains(docXML, want) {
			t.Fatalf("card print DOCX missing %q", want)
		}
	}
}

func TestProtocolLockAndAssistantSyncHelpers(t *testing.T) {
	protoDoc := Document{
		TypeCode: "протокол",
		ProtocolData: map[string]any{
			"locked_by_next_protocol_id": "44444444-4444-4444-8444-444444444444",
		},
	}
	if !isProtocolLocked(protoDoc) {
		t.Fatal("expected protocol with locked_by_next_protocol_id to be locked")
	}
	err := checkProtocolEditable(protoDoc)
	if !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), ErrMsgProtocolLocked) {
		t.Fatalf("expected ErrConflict with %q, got %v", ErrMsgProtocolLocked, err)
	}

	unlocked := Document{TypeCode: "протокол", ProtocolData: map[string]any{}}
	if err := checkProtocolEditable(unlocked); err != nil {
		t.Fatalf("expected unlocked protocol to be editable, got %v", err)
	}

	// Verify syncProtocolDataItemsOnAction updates multi-assignee items on shift_due and close_tasks.
	data := map[string]any{
		"tasks": []any{
			map[string]any{
				"text": "Подготовить отчёт",
				"assignees": []any{
					map[string]any{"user_id": "u1", "due_date": "2026-12-01"},
					map[string]any{"user_id": "u2", "due_date": "2026-12-01"},
				},
			},
		},
	}
	syncProtocolDataItemsOnAction(data, map[string]bool{"u1": true}, "shift_due", "2026-12-10")
	asgs := data["tasks"].([]any)[0].(map[string]any)["assignees"].([]any)
	if asgs[0].(map[string]any)["due_date"] != "2026-12-10" {
		t.Fatalf("expected u1 due_date shifted to 2026-12-10, got %v", asgs[0])
	}
	if asgs[1].(map[string]any)["due_date"] != "2026-12-01" {
		t.Fatalf("expected u2 due_date untouched, got %v", asgs[1])
	}

	syncProtocolDataItemsOnAction(data, map[string]bool{"u2": true}, "close_tasks", "")
	if asgs[1].(map[string]any)["done"] != true {
		t.Fatalf("expected u2 marked done=true, got %v", asgs[1])
	}
}

func TestDueExtensionDefaultsAndContractSubtypeLinks(t *testing.T) {
	base := time.Date(2026, 12, 1, 17, 0, 0, 0, time.UTC)
	got := defaultProposedDue(&base, time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC))
	if got.Format("2006-01-02") != "2026-12-03" {
		t.Fatalf("expected old_due_at + 2 days (2026-12-03), got %s", got.Format("2006-01-02"))
	}

	gotNow := defaultProposedDue(nil, time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC))
	if gotNow.Format("2006-01-02") != "2026-11-28" {
		t.Fatalf("expected now + 2 days (2026-11-28), got %s", gotNow.Format("2006-01-02"))
	}

	parsed, err := parseDeadlineInput("2026-12-15")
	if err != nil || parsed.Format("2006-01-02") != "2026-12-15" {
		t.Fatalf("unexpected parseDeadlineInput result: %v, %v", parsed, err)
	}
	if _, err := parseDeadlineInput("bad-date"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid on bad date, got %v", err)
	}

	// Contract subtypes (type_code = 'договор') can link via приложение, допсоглашение, спецификация, протокол_разногласий.
	for _, lt := range []string{"приложение", "допсоглашение", "спецификация", "протокол_разногласий"} {
		if err := checkLinkPair("d1", "договор", "Подписан", "d2", "договор", "Черновик", lt); err != nil {
			t.Fatalf("expected contract->contract subtype link %s to succeed, got %v", lt, err)
		}
	}
	if err := checkLinkPair("p1", "протокол", "Подписан", "p2", "протокол", "Черновик", "основание"); err != nil {
		t.Fatalf("expected protocol->protocol основание link to succeed, got %v", err)
	}
}
