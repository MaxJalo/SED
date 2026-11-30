package store

import (
	"testing"
	"time"
)

func TestDepartmentHead(t *testing.T) {
	people := []Colleague{
		{UserID: "dir", DepartmentCode: "SHOP", Roles: []string{"manager", "signer"}},
		{UserID: "eng", DepartmentCode: "SHOP", ManagerID: "dir", Roles: []string{"executor"}},
		{UserID: "tech", DepartmentCode: "SHOP", ManagerID: "dir", Roles: []string{"author"}},
		{UserID: "other", DepartmentCode: "OFFICE", ManagerID: "dir", Roles: []string{"clerk"}},
	}
	if got := DepartmentHead(people, "SHOP"); got != "dir" {
		t.Fatalf("руководитель отдела SHOP: %s", got)
	}
	outside := []Colleague{
		{UserID: "boss", DepartmentCode: "EXEC", Roles: []string{"manager"}},
		{UserID: "eng", DepartmentCode: "LAB", ManagerID: "boss", Roles: []string{"executor"}},
		{UserID: "tech", DepartmentCode: "LAB", ManagerID: "boss", Roles: []string{"author"}},
	}
	if got := DepartmentHead(outside, "LAB"); got != "boss" {
		t.Fatalf("руководитель может быть выше отдела, получили %s", got)
	}
	tiedWithCEO := []Colleague{
		{UserID: "ceo", DepartmentCode: "EXEC", Position: "Директор", Roles: []string{"manager", "signer"}},
		{UserID: "head", DepartmentCode: "LAB", Position: "Начальник отдела", ManagerID: "ceo", Roles: []string{"manager"}},
		{UserID: "eng", DepartmentCode: "LAB", Position: "Инженер", ManagerID: "head", Roles: []string{"author"}},
	}
	if got := DepartmentHead(tiedWithCEO, "LAB"); got != "head" {
		t.Fatalf("должен выбираться начальник своего отдела head, а не внешний директор: %s", got)
	}
}

func TestAssignmentGridBuildsParallelExecAndSequentialReviewers(t *testing.T) {
	existing := []RouteStepView{
		{StepID: "s-sign", OrderNo: 1, Kind: "signing", IsMandatory: true, IsBlocking: true, DueDays: 2, AssigneeRole: "signer"},
	}
	rows := []map[string]any{
		{"executor_user_id": "exec-1", "reviewer_user_id": "rev-1", "task_text": "Подготовить расчёт"},
		{"executor_user_id": "exec-2", "reviewer_user_id": "rev-2", "task_text": "Проверить смету"},
	}
	steps, ok := buildDraftStepsFromAssignmentGrid(existing, rows)
	if !ok {
		t.Fatal("expected assignment mode to be detected")
	}
	if len(steps) != 5 {
		t.Fatalf("expected 5 steps (1 mandatory + 2 parallel exec + 2 seq review), got %d", len(steps))
	}
	if steps[0].StepID != "s-sign" || steps[0].OrderNo != 1 {
		t.Fatalf("unexpected step[0]: %+v", steps[0])
	}
	if steps[1].Kind != "execution" || steps[2].Kind != "execution" || steps[1].OrderNo != steps[2].OrderNo || steps[1].OrderNo != 2 {
		t.Fatalf("expected parallel execution at order 2, got %+v and %+v", steps[1], steps[2])
	}
	if steps[3].Kind != "approval" || steps[3].AssigneeUserID != "rev-1" || steps[3].OrderNo != 3 {
		t.Fatalf("expected sequential reviewer 1 at order 3, got %+v", steps[3])
	}
	if steps[4].Kind != "approval" || steps[4].AssigneeUserID != "rev-2" || steps[4].OrderNo != 4 {
		t.Fatalf("expected sequential reviewer 2 at order 4, got %+v", steps[4])
	}
	dated, ok := buildDraftStepsFromAssignmentGrid(existing, []map[string]any{
		{"executor_user_id": "exec-1", "reviewer_user_id": "rev-1", "task_text": "Срок", "due_date": time.Now().UTC().AddDate(0, 0, 10).Format("2006-01-02")},
	})
	if !ok || len(dated) < 2 || dated[1].DueDays != 10 {
		t.Fatalf("срок руководителя должен стать сроком исполнения, получили %+v", dated)
	}
}
