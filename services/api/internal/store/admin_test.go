package store

import (
	"errors"
	"testing"
)

func TestValidateAccessPermissions(t *testing.T) {
	for _, perm := range []string{"read", "write", "edit"} {
		if err := validateRoleGrant(perm); err != nil {
			t.Fatalf("expected %s to be valid, got %v", perm, err)
		}
	}
	for _, role := range []string{"author", "observer", "signer", "approver", "clerk", "admin"} {
		if err := validateRoleGrant(role); err != nil {
			t.Fatalf("expected route role %s to be grantable, got %v", role, err)
		}
	}
	if err := validateRoleGrant("registration"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected unknown role to be rejected, got %v", err)
	}
	if _, err := validatePermissionSet([]string{"clerk"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected functional role to stay out of the permission set, got %v", err)
	}
	clean, err := validatePermissionSet([]string{"read", "write", "read", "edit"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(clean) != 3 {
		t.Fatalf("expected 3 unique permissions, got %v", clean)
	}
}

func TestValidateTemplateStepsRejectsUnknownKind(t *testing.T) {
	err := validateTemplateSteps([]RouteTemplateStep{{
		OrderNo: 1, Kind: "registration", AssigneeRole: "clerk", DueDays: 1, Blocking: true,
	}})
	if err != nil {
		t.Fatalf("expected registration to be a template step, got %v", err)
	}
	err = validateTemplateSteps([]RouteTemplateStep{{
		OrderNo: 1, Kind: "approval", AssigneeRole: "approver", DueDays: 1, ConditionRule: "invented",
	}})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected unknown condition to be rejected, got %v", err)
	}
	err = validateTemplateSteps([]RouteTemplateStep{{
		OrderNo: 1, Kind: "vote", AssigneeRole: "approver", DueDays: 1,
	}})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected invalid kind, got %v", err)
	}
	err = validateTemplateSteps([]RouteTemplateStep{{
		OrderNo: 1, Kind: "approval", AssigneeRole: "approver", DueDays: 2, Blocking: true,
	}})
	if err != nil {
		t.Fatalf("expected valid step, got %v", err)
	}
	err = validateTemplateSteps([]RouteTemplateStep{{
		OrderNo: 1, Kind: "approval", AssigneeRole: "approver", DueDays: 1, IsAffirmation: true,
	}})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected affirmation to stay a signing step, got %v", err)
	}
	err = validateTemplateSteps([]RouteTemplateStep{{
		OrderNo: 1, Kind: "signing", AssigneeRole: "signer", DueDays: 1, IsAffirmation: true,
		Spawns: []RouteSpawn{{Target: "приказ", AuthorUserID: ""}},
	}})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected a spawn row without a person to be rejected, got %v", err)
	}
}

func TestProcessTypeCodeAndCreateRight(t *testing.T) {
	code, err := processTypeCode("Служебная проверка")
	if err != nil || code != "процесс_служебная_проверка" {
		t.Fatalf("code = %q, err = %v", code, err)
	}
	if _, err := processTypeCode("   "); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected empty name to be rejected, got %v", err)
	}
	worker := Actor{Roles: []string{"author", "executor"}}
	if !worker.CanCreateType("процесс_служебная_проверка") {
		t.Fatal("a worker should be able to start a created process type")
	}
	if worker.CanCreateType("неизвестный_вид") {
		t.Fatal("an unknown catalog type stays closed")
	}
	if (Actor{Roles: []string{"observer"}}).CanCreateType("процесс_служебная_проверка") {
		t.Fatal("an observer should not start a process")
	}
	if !isCustomProcess("процесс_служебная_проверка") || isCustomProcess("приказ") {
		t.Fatal("only a created process type can be renamed or deleted")
	}
	if err := validateTypeActions([]TypeAction{{Label: "Принять", Kind: "approval", Decision: "approve"}}); err != nil {
		t.Fatalf("expected a matching button, got %v", err)
	}
	if err := validateTypeActions([]TypeAction{{Label: "Подписать", Kind: "approval", Decision: "sign"}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected a button that does not fit the step, got %v", err)
	}
}

func TestClosingFollowUp(t *testing.T) {
	vac := closingFollowUpFor("заявление_отпуск", "execution", "Оформление приказа в кадрах")
	if vac.done || vac.kind != "acknowledgment" || vac.audience != "author" || vac.caption != closingAckCaption {
		t.Fatalf("заявление должно завершаться ознакомлением автора: %+v", vac)
	}
	task := closingFollowUpFor("поручение", "execution", "")
	if task.kind != "approval" || task.audience != "author" || task.caption != executionControlCaption {
		t.Fatalf("поручение после исполнения ждёт контроль автора: %+v", task)
	}
	req := closingFollowUpFor("заявка", "execution", "")
	if req.kind != "approval" || req.audience != "author" {
		t.Fatalf("заявка после исполнения ждёт контроль автора: %+v", req)
	}
	afterControl := closingFollowUpFor("поручение", "approval", executionControlCaption)
	if afterControl.kind != "acknowledgment" || afterControl.audience != "executor" {
		t.Fatalf("после контроля ознакомление получает исполнитель: %+v", afterControl)
	}
	done := closingFollowUpFor("заявление_отпуск", "acknowledgment", closingAckCaption)
	if !done.done {
		t.Fatalf("повторное ознакомление не должно открывать новый этап")
	}
}

func TestBindRouteStepIDsKeepsMandatoryApproval(t *testing.T) {
	existing := []existingStepMeta{
		{ID: "step-approval", OrderNo: 1, Kind: "approval", Mandatory: true, OrderLocked: true},
		{ID: "step-hr", OrderNo: 2, Kind: "execution", Mandatory: true, OrderLocked: true},
	}
	got := bindRouteStepIDs(existing, []RouteStepEditInput{
		{OrderNo: 1, Kind: "approval", AssigneeUserID: "boss"},
		{OrderNo: 2, Kind: "execution", AssigneeUserID: "hr"},
	})
	if got[0].StepID != "step-approval" || got[1].StepID != "step-hr" {
		t.Fatalf("обязательные шаги не сопоставились: %+v", got)
	}
	if err := validateRouteStepsEdit(existing, got); err != nil {
		t.Fatalf("сохранение заявления не должно удалять согласование: %v", err)
	}
}

func TestMergeRolesKeepsUniqueOrder(t *testing.T) {
	got := MergeRoles([]string{"manager"}, []string{"read", "write", "read"})
	want := []string{"manager", "read", "write"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v", got)
		}
	}
}
