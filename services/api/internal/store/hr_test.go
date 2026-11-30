package store

import (
	"errors"
	"slices"
	"testing"
)

func TestHRContourPermissionsAndTypes(t *testing.T) {
	hrActor := Actor{
		UserID:           "hr-1",
		OrganizationCode: "ORG-01",
		Roles:            []string{"author"},
		ContourLevels:    map[string]string{HRContourDomain: ContourLevelLead},
	}
	safetyActor := Actor{
		UserID:           "sec-1",
		OrganizationCode: "ORG-01",
		Roles:            []string{"author"},
		ContourLevels:    map[string]string{HRContourDomain: ContourLevelLead},
		ContourTypeCodes: map[string][]string{HRContourDomain: SafetyTypeCodes},
	}
	otherManager := Actor{
		UserID:           "mgr-1",
		OrganizationCode: "ORG-01",
		Roles:            []string{"author", "manager"},
	}

	if !hrActor.CanCreateInDomain("приказ_прием", HRContourDomain) {
		t.Fatal("HR lead must be able to create приказ_прием in кадры")
	}
	if !hrActor.CanCreateInDomain("инструкция_от", HRContourDomain) {
		t.Fatal("HR lead must be able to create инструкция_от in кадры")
	}
	if !safetyActor.CanCreateInDomain("инструкция_от", HRContourDomain) {
		t.Fatal("Safety lead must be able to create инструкция_от")
	}
	if safetyActor.CanCreateInDomain("трудовой_договор", HRContourDomain) {
		t.Fatal("Safety lead must not create трудовой_договор")
	}
	if safetyActor.CanCreateInDomain("табель", HRContourDomain) {
		t.Fatal("Safety lead must not create табель")
	}
	if otherManager.CanCreateInDomain("приказ_прием", HRContourDomain) {
		t.Fatal("Manager without кадры grant must not create HR documents")
	}
	if hrActor.CanCreateInDomain("приказ_прием", "общий") {
		t.Fatal("HR type must not be created outside кадры")
	}
}

func TestHRStreamKindAndNumberCodes(t *testing.T) {
	if got := streamKind("приказ_прием"); got != "личный_состав" {
		t.Fatalf("expected личный_состав, got %s", got)
	}
	if got := streamKind("трудовой_договор"); got != "внутренний" {
		t.Fatalf("expected внутренний, got %s", got)
	}
	if code, _ := numberCode("приказ_отпуск", ""); code != "ЛС" {
		t.Fatalf("expected ЛС, got %s", code)
	}
	if code, _ := numberCode("табель", ""); code != "ТБ" {
		t.Fatalf("expected ТБ, got %s", code)
	}
}

func TestHRStepAssigneesAndAckFanout(t *testing.T) {
	colleagues := []Colleague{
		{UserID: "dir-1", OrganizationCode: "ORG-01", DepartmentCode: "DIR", DepartmentName: "Руководство", Roles: []string{"manager", "signer"}},
		{UserID: "head-1", OrganizationCode: "ORG-01", DepartmentCode: "D1", DepartmentName: "Цех 1", Roles: []string{"manager"}},
		{UserID: "emp-1", OrganizationCode: "ORG-01", DepartmentCode: "D1", DepartmentName: "Цех 1", Roles: []string{"author"}},
		{UserID: "emp-2", OrganizationCode: "ORG-01", DepartmentCode: "D2", DepartmentName: "Цех 2", Roles: []string{"author"}},
	}
	doc := Document{
		ID:                  "doc-1",
		OrganizationCode:    "ORG-01",
		BusinessDomain:      HRContourDomain,
		TypeCode:            "приказ_отпуск",
		AddresseeUserID:     "emp-1",
		AddresseeDepartment: "D1",
		TargetDepartments:   []string{"D1"},
		OrgSnapshot:         &OrganizationProfile{DirectorUserID: "dir-1"},
	}

	gotSigner, err := resolveStepAssignee(stepRow{Kind: "signing", AssigneeRole: "signer"}, doc, colleagues)
	if err != nil || gotSigner != "dir-1" {
		t.Fatalf("expected dir-1 for HR signing, got %q (err=%v)", gotSigner, err)
	}
	gotAddr, err := resolveStepAssignee(stepRow{Kind: "acknowledgment", AssigneeRole: "addressee"}, doc, colleagues)
	if err != nil || gotAddr != "emp-1" {
		t.Fatalf("expected emp-1 for addressee, got %q (err=%v)", gotAddr, err)
	}
	gotHead, err := resolveStepAssignee(stepRow{Kind: "approval", AssigneeRole: "department_head"}, doc, colleagues)
	if err != nil || gotHead != "head-1" {
		t.Fatalf("expected head-1 for department_head, got %q (err=%v)", gotHead, err)
	}
	ackList := resolveHRDepartmentAckAssignees(doc, colleagues)
	if !slices.Contains(ackList, "head-1") || !slices.Contains(ackList, "emp-1") || slices.Contains(ackList, "emp-2") {
		t.Fatalf("unexpected department ack list: %v", ackList)
	}
}

func TestValidateOrgProfileDigits(t *testing.T) {
	if err := validateDigits("7707083893", []int{10, 12}, "ИНН"); err != nil {
		t.Fatalf("valid INN rejected: %v", err)
	}
	if err := validateDigits("123", []int{10, 12}, "ИНН"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid for short INN, got %v", err)
	}
	if err := validateDigits("1027700132195", []int{13, 15}, "ОГРН"); err != nil {
		t.Fatalf("valid OGRN rejected: %v", err)
	}
}

func TestHRRequestsPermissionsAndValidation(t *testing.T) {
	worker := Actor{
		UserID:           "emp-1",
		OrganizationCode: "ORG-01",
		DepartmentCode:   "D1",
		Roles:            []string{"author"},
	}
	for _, tc := range []string{
		"заявление_отпуск",
		"заявление_отгул_выходной",
		"заявление_отгул_без_сохранения",
		"заявление_увольнение",
		"заявление_иное",
		"заявление_расчетный_листок",
		"заявление_банк",
	} {
		if !worker.CanCreateInDomain(tc, HRContourDomain) {
			t.Fatalf("worker must be able to create %s in кадры", tc)
		}
		if worker.CanCreateInDomain(tc, "общий") {
			t.Fatalf("worker must not create %s outside кадры", tc)
		}
		if got := streamKind(tc); got != "внутренний" {
			t.Fatalf("expected внутренний for %s, got %s", tc, got)
		}
	}
	if worker.CanCreateInDomain("приказ_отгул_выходной", HRContourDomain) {
		t.Fatal("worker must not create HR order")
	}
	if got := streamKind("приказ_отгул_выходной"); got != "личный_состав" {
		t.Fatalf("expected личный_состав for приказ_отгул_выходной, got %s", got)
	}
	if got := streamKind("приказ_отгул_без_сохранения"); got != "личный_состав" {
		t.Fatalf("expected личный_состав for приказ_отгул_без_сохранения, got %s", got)
	}
	if got := HROrderTypeForRequest("заявление_отпуск"); got != "приказ_отпуск" {
		t.Fatalf("expected приказ_отпуск, got %s", got)
	}
	if got := HROrderTypeForRequest("заявление_отгул_выходной"); got != "приказ_отгул_выходной" {
		t.Fatalf("expected приказ_отгул_выходной, got %s", got)
	}
	if got := HROrderTypeForRequest("заявление_отгул_без_сохранения"); got != "приказ_отгул_без_сохранения" {
		t.Fatalf("expected приказ_отгул_без_сохранения, got %s", got)
	}
	if got := HROrderTypeForRequest("заявление_увольнение"); got != "приказ_увольнение" {
		t.Fatalf("expected приказ_увольнение, got %s", got)
	}
	if got := HROrderTypeForRequest("заявление_иное"); got != "" {
		t.Fatalf("expected empty order type for заявление_иное, got %s", got)
	}

	if err := validateRequiredFields(CreateInput{TypeCode: "заявление_отпуск", Title: "Отпуск"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid when period_start missing, got %v", err)
	}
	if err := validateRequiredFields(CreateInput{TypeCode: "заявление_увольнение", Title: "Увольнение", PeriodStart: "2026-12-01"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid when dismissal reason missing, got %v", err)
	}
	if err := validateRequiredFields(CreateInput{TypeCode: "заявление_иное", Title: "Прошу"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid when body missing for заявление_иное, got %v", err)
	}
	if err := validateRequiredFields(CreateInput{TypeCode: "заявление_отпуск", Title: "Отпуск", PeriodStart: "2026-12-01", PeriodEnd: "2026-12-14"}); err != nil {
		t.Fatalf("unexpected error for valid vacation request: %v", err)
	}

	var s Store
	_, _, err := s.CreateDocument(t.Context(), worker, "k1", "h1", CreateInput{
		TypeCode:        "заявление_отпуск",
		BusinessDomain:  HRContourDomain,
		Title:           "Чужое заявление",
		AddresseeUserID: "emp-2",
		PeriodStart:     "2026-12-01",
		PeriodEnd:       "2026-12-14",
	}, nil)
	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden when creating request for another employee, got %v", err)
	}
}

func TestHRRequestRouteAssignees(t *testing.T) {
	colleagues := []Colleague{
		{UserID: "dir-1", OrganizationCode: "ORG-01", DepartmentCode: "DIR", DepartmentName: "Руководство", Roles: []string{"manager", "signer"}},
		{UserID: "head-1", OrganizationCode: "ORG-01", DepartmentCode: "D1", DepartmentName: "Цех 1", ManagerID: "dir-1", Roles: []string{"manager"}},
		{UserID: "emp-1", OrganizationCode: "ORG-01", DepartmentCode: "D1", DepartmentName: "Цех 1", ManagerID: "head-1", Roles: []string{"author"}},
		{UserID: "emp-2", OrganizationCode: "ORG-01", DepartmentCode: "D1", DepartmentName: "Цех 1", ManagerID: "head-1", Roles: []string{"author"}},
		{UserID: "hr-head", OrganizationCode: "ORG-01", DepartmentCode: "HR", DepartmentName: HRDeptName, ManagerID: "dir-1", Roles: []string{"manager"}},
		{UserID: "hr-spec", OrganizationCode: "ORG-01", DepartmentCode: "HR", DepartmentName: HRDeptName, ManagerID: "hr-head", Roles: []string{"author"}},
		{UserID: "hr-spec-2", OrganizationCode: "ORG-01", DepartmentCode: "HR", DepartmentName: HRDeptName, ManagerID: "hr-head", Roles: []string{"author"}},
	}

	empDoc := Document{
		ID:                  "req-1",
		OrganizationCode:    "ORG-01",
		BusinessDomain:      HRContourDomain,
		TypeCode:            "заявление_отпуск",
		AuthorUserID:        "emp-1",
		AddresseeUserID:     "emp-1",
		AddresseeDepartment: "D1",
		OrgSnapshot:         &OrganizationProfile{DirectorUserID: "dir-1"},
	}
	gotEmpApprover, err := resolveStepAssignee(stepRow{Kind: "approval", AssigneeRole: "request_approver"}, empDoc, colleagues)
	if err != nil || gotEmpApprover != "head-1" {
		t.Fatalf("expected head-1 for employee request, got %q (err=%v)", gotEmpApprover, err)
	}

	headDoc := empDoc
	headDoc.AuthorUserID = "head-1"
	headDoc.AddresseeUserID = "head-1"
	gotHeadApprover, err := resolveStepAssignee(stepRow{Kind: "approval", AssigneeRole: "request_approver"}, headDoc, colleagues)
	if err != nil || gotHeadApprover != "dir-1" {
		t.Fatalf("expected dir-1 for department head request, got %q (err=%v)", gotHeadApprover, err)
	}

	gotHR, err := resolveStepAssignee(stepRow{Kind: "execution", AssigneeRole: "hr_head"}, empDoc, colleagues)
	if err != nil || gotHR != "hr-head" {
		t.Fatalf("expected hr-head for HR step, got %q (err=%v)", gotHR, err)
	}
}
