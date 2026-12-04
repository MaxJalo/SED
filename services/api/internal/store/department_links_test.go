package store

import (
	"strings"
	"testing"
)

func TestDepartmentCodeOK(t *testing.T) {
	name := "Сектор по внедрению искусственного интеллекта"
	if !departmentCodeOK(name) {
		t.Fatal("department name must fit")
	}
	if departmentCodeOK(strings.Repeat("отдел", 80)) {
		t.Fatal("a few hundred characters is the ceiling")
	}
}

func TestDepartmentLinkCycles(t *testing.T) {
	links := map[string]string{"shop": "plant", "line": "shop"}
	if !departmentLinkCycles(links, "plant", "line") {
		t.Fatal("plant must not report to its own line")
	}
	if departmentLinkCycles(links, "office", "plant") {
		t.Fatal("a free department can report to the plant")
	}
	if !departmentLinkCycles(links, "shop", "shop") {
		t.Fatal("a department cannot report to itself")
	}
}

func TestManualLinkDoesNotGrantArrangeToObserver(t *testing.T) {
	observer := Actor{Roles: []string{"observer"}}
	if observer.canArrangeDepartments() {
		t.Fatal("an observer must not draw department links")
	}
	lead := Actor{Roles: []string{"author"}, ContourLevels: map[string]string{HRContourDomain: ContourLevelLead}}
	if !lead.canArrangeDepartments() {
		t.Fatal("personnel lead can draw a manual link")
	}
}
