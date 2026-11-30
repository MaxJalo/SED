package desk

import (
	"testing"
	"time"
)

func TestDueIsCriticalWithinOneDay(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	if !dueIsCritical(now.Add(20*time.Hour), now) {
		t.Fatal("a due date inside one day is critical")
	}
	if dueIsCritical(now.Add(48*time.Hour), now) {
		t.Fatal("two days is not the one-day warning")
	}
	if dueIsCritical(now.Add(-time.Hour), now) {
		t.Fatal("an overdue task is not a shift offer")
	}
}

func dueIsCritical(due, now time.Time) bool {
	if !due.After(now) {
		return false
	}
	return !due.After(now.Add(24 * time.Hour))
}
