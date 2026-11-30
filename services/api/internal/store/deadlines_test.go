package store

import (
	"errors"
	"testing"
)

func TestValidateControlDue(t *testing.T) {
	if err := validateControlDue("", "2026-12-20"); err != nil {
		t.Fatalf("empty control date is a clear, got %v", err)
	}
	if err := validateControlDue("2026-12-10", ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("control date without official due must be invalid, got %v", err)
	}
	if err := validateControlDue("2026-12-20", "2026-12-20"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("control date equal to official due must be invalid, got %v", err)
	}
	if err := validateControlDue("2026-12-21", "2026-12-20"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("control date after official due must be invalid, got %v", err)
	}
	if err := validateControlDue("2026-12-19", "2026-12-20"); err != nil {
		t.Fatalf("control date before official due must pass, got %v", err)
	}
}

func TestOfficialDueApprover(t *testing.T) {
	colleagues := []Colleague{
		{UserID: "boss", DepartmentCode: "d1", Roles: []string{"manager"}},
		{UserID: "emp", DepartmentCode: "d1", ManagerID: "boss", Roles: []string{"executor"}},
		{UserID: "sec", DepartmentCode: "d1", Roles: []string{"clerk"}},
	}
	if got := OfficialDueApprover(colleagues, "sec"); got != "sec" {
		t.Fatalf("secretary who created the card approves, got %s", got)
	}
	if got := OfficialDueApprover(colleagues, "emp"); got != "boss" {
		t.Fatalf("department head approves a regular author's card, got %s", got)
	}
	if got := OfficialDueApprover(colleagues, "missing"); got != "missing" {
		t.Fatalf("unknown author stays the approver, got %s", got)
	}
}

func TestExecutionReportClosesChain(t *testing.T) {
	if !executionReportClosesChain("исполнено") || !executionReportClosesChain("ожидает_подтверждения") {
		t.Fatal("a submitted execution report closes the reminder and the rest of the chain")
	}
	if executionReportClosesChain("назначена") {
		t.Fatal("an open execution task must keep the reminder unborn")
	}
}

func TestReminderDoesNotCountAsUrgent(t *testing.T) {
	if reminderCountsAsUrgent("напоминание") {
		t.Fatal("a control reminder must not enter the urgent queue")
	}
	if !reminderCountsAsUrgent("execution") {
		t.Fatal("execution tasks keep the urgent rule")
	}
}
