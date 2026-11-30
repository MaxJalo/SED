package store

import "testing"

func TestHandOffStaysInsideDepartment(t *testing.T) {
	colleagues := []Colleague{
		{UserID: "head", OrganizationCode: "org", DepartmentCode: "shop", DepartmentParentCode: "plant", ManagerID: "director", Roles: []string{"manager"}},
		{UserID: "worker", OrganizationCode: "org", DepartmentCode: "shop", DepartmentParentCode: "plant", ManagerID: "head"},
		{UserID: "child", OrganizationCode: "org", DepartmentCode: "line", DepartmentParentCode: "shop", ManagerID: "head"},
		{UserID: "other", OrganizationCode: "org", DepartmentCode: "office", DepartmentParentCode: "plant", ManagerID: "director"},
	}
	actor := Actor{UserID: "head", OrganizationCode: "org", DepartmentCode: "shop", Roles: []string{"manager"}}
	if !canHandOffStep(colleagues, actor, "head") {
		t.Fatal("руководитель передаёт свой шаг")
	}
	if !canHandOffStep(colleagues, actor, "worker") {
		t.Fatal("руководитель передаёт шаг сотрудника своего отдела")
	}
	if !inHandOffScope(colleagues, actor, "worker") || !inHandOffScope(colleagues, actor, "child") {
		t.Fatal("видны свой отдел и подчинённое подразделение")
	}
	if inHandOffScope(colleagues, actor, "other") {
		t.Fatal("чужой отдел не входит в передачу")
	}
	peer := Actor{UserID: "worker", OrganizationCode: "org", DepartmentCode: "shop", Roles: []string{"executor"}}
	if canHandOffStep(colleagues, peer, "head") {
		t.Fatal("участник без роли руководителя не меняет исполнителя")
	}
}
