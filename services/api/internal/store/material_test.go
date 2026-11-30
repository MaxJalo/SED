package store

import "testing"

func TestStimulationTaskIDs(t *testing.T) {
	if got := stimulationTaskIDs(nil); len(got) != 0 {
		t.Fatalf("empty data, got %v", got)
	}
	if got := stimulationTaskIDs(map[string]any{"overdue_task_ids": []any{"a"}}); len(got) != 0 {
		t.Fatalf("flag is required, got %v", got)
	}
	got := stimulationTaskIDs(map[string]any{
		"material_stimulation": true,
		"overdue_task_ids":     []any{"task-1", "", "task-2"},
	})
	if len(got) != 2 || got[0] != "task-1" || got[1] != "task-2" {
		t.Fatalf("got %v", got)
	}
}
