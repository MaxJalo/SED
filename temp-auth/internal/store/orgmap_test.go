package store

import "testing"

func TestOrgMapKeepsDepartmentParent(t *testing.T) {
	st := NewStore([]User{
		{UserID: "root", FullName: "Директор", Position: "Директор", DepartmentCode: "ROOT", DepartmentName: "Дирекция", OrganizationCode: "ORG"},
		{UserID: "boss", FullName: "Начальник цеха", Position: "Начальник цеха", DepartmentCode: "SHOP", DepartmentName: "Цех", DepartmentParentCode: "ROOT", OrganizationCode: "ORG"},
		{UserID: "hand", FullName: "Слесарь", Position: "Слесарь", DepartmentCode: "SHOP", DepartmentName: "Цех", DepartmentParentCode: "ROOT", OrganizationCode: "ORG", ManagerID: "boss"},
		{UserID: "other", FullName: "Чужой", DepartmentCode: "OPS", DepartmentName: "Операции", OrganizationCode: "ORG-2"},
	})
	got := st.OrgMap("ORG")
	if len(got.Units) != 2 || len(got.Members) != 3 {
		t.Fatalf("units %d members %d", len(got.Units), len(got.Members))
	}
	var shop OrgUnit
	for _, unit := range got.Units {
		if unit.ID == "SHOP" {
			shop = unit
		}
	}
	if shop.ParentID != "ROOT" {
		t.Fatalf("parent = %q", shop.ParentID)
	}
	if shop.HeadFIO != "Начальник цеха" {
		t.Fatalf("head = %q", shop.HeadFIO)
	}
	for _, member := range got.Members {
		if member.FIO == "Слесарь" && member.UnitID != "SHOP" {
			t.Fatalf("unit = %q", member.UnitID)
		}
	}
}
