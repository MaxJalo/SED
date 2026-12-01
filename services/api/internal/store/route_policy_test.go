package store

import (
	"errors"
	"testing"
)

func TestDraftRouteAndTemplatePermissions(t *testing.T) {
	doc := Document{AuthorUserID: "author-1"}
	clerk := Actor{UserID: "clerk-1", Roles: []string{"clerk"}}
	mgrOwner := Actor{UserID: "author-1", Roles: []string{"manager"}}
	mgrOther := Actor{UserID: "mgr-2", Roles: []string{"manager"}}
	plainAuthor := Actor{UserID: "author-1", Roles: []string{"author"}}

	if !canEditDraftRoute(clerk, doc, "") {
		t.Fatal("канцелярия должна менять любой маршрут")
	}
	if !canEditDraftRoute(mgrOwner, doc, "") {
		t.Fatal("руководитель должен менять свой созданный маршрут")
	}
	if !canEditDraftRoute(mgrOther, doc, "mgr-2") {
		t.Fatal("руководитель должен менять сохранённый им маршрут")
	}
	if canEditDraftRoute(mgrOther, doc, "author-1") {
		t.Fatal("руководитель не должен менять чужой маршрут")
	}
	if !canEditDraftRoute(plainAuthor, doc, "author-1") {
		t.Fatal("автор должен иметь возможность добавлять этапы в свой черновик")
	}

	if !canSaveRouteTemplate(clerk, "") {
		t.Fatal("канцелярия должна менять системные шаблоны")
	}
	if canSaveRouteTemplate(mgrOther, "") || canSaveRouteTemplate(mgrOther, "author-1") {
		t.Fatal("руководитель не должен менять системный или чужой шаблон")
	}
	if !canSaveRouteTemplate(mgrOwner, "author-1") {
		t.Fatal("руководитель должен менять свой сохранённый шаблон")
	}
}

func TestStandardStepCannotBeEditedOrRemoved(t *testing.T) {
	existing := []existingStepMeta{
		{ID: "std-1", OrderNo: 1, Kind: "approval", Caption: "Юридический отдел", AssigneeRole: "approver", AssigneeUserID: "jur-1", StandardLocked: true},
	}
	if err := validateRouteStepsEdit(existing, []RouteStepEditInput{{StepID: "std-1", OrderNo: 1, Kind: "approval", Caption: "Юридический отдел", AssigneeRole: "approver", AssigneeUserID: "other"}}); !errors.Is(err, ErrConflict) {
		t.Fatalf("нельзя менять исполнителя стандартного шага, получено: %v", err)
	}
	if err := validateRouteStepsEdit(existing, []RouteStepEditInput{{StepID: "other", OrderNo: 1, Kind: "approval"}}); !errors.Is(err, ErrConflict) {
		t.Fatalf("нельзя удалять стандартный шаг, получено: %v", err)
	}
	if err := validateRouteStepsEdit(existing, []RouteStepEditInput{
		{StepID: "std-1", OrderNo: 1, Kind: "approval", Caption: "Юридический отдел", AssigneeRole: "approver", AssigneeUserID: "jur-1", IsStandardLocked: true},
		{OrderNo: 2, Kind: "approval", Caption: "Канцелярия", IsStandardLocked: true, AddedByUser: true},
	}); err != nil {
		t.Fatalf("добавление ещё одного стандартного шага должно быть разрешено: %v", err)
	}

	tplExisting := []RouteTemplateStep{{ID: "t1", OrderNo: 1, Kind: "approval", Caption: "Юридический отдел", AssigneeRole: "approver", IsStandardLocked: true}}
	if err := validateTemplateLockedSteps(tplExisting, []RouteTemplateStep{{ID: "t1", OrderNo: 1, Kind: "signing", Caption: "Юридический отдел", AssigneeRole: "approver", IsStandardLocked: true}}); !errors.Is(err, ErrConflict) {
		t.Fatalf("нельзя менять тип стандартного шага в шаблоне, получено: %v", err)
	}

	baseOnly := []existingStepMeta{
		{ID: "base-1", OrderNo: 1, Kind: "approval", AssigneeRole: "approver", DueDays: 2, AddedByUser: false},
	}
	if err := validateRouteStepsEdit(baseOnly, []RouteStepEditInput{{StepID: "base-1", OrderNo: 1, Kind: "signing", AssigneeRole: "approver", DueDays: 2}}, false); !errors.Is(err, ErrConflict) {
		t.Fatalf("обычный сотрудник не должен менять основной шаг шаблона: %v", err)
	}
	if err := validateRouteStepsEdit(baseOnly, []RouteStepEditInput{
		{StepID: "base-1", OrderNo: 1, Kind: "approval", AssigneeRole: "approver", DueDays: 2},
		{OrderNo: 2, Kind: "approval", AssigneeUserID: "extra-1", DueDays: 2, AddedByUser: true},
	}, false); err != nil {
		t.Fatalf("обычный сотрудник должен мочь добавлять свой шаг: %v", err)
	}
}
