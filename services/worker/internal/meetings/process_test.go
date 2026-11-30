package meetings

import (
	"strings"
	"testing"
	"time"
)

func TestNextOccurrence(t *testing.T) {
	baseStart := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	baseEnd := time.Date(2026, 11, 24, 11, 0, 0, 0, time.UTC)

	if s, e, ok := NextOccurrence(baseStart, baseEnd, "daily"); !ok || !s.Equal(baseStart.AddDate(0, 0, 1)) || !e.Equal(baseEnd.AddDate(0, 0, 1)) {
		t.Fatalf("daily mismatch: %v %v %v", s, e, ok)
	}
	if s, _, ok := NextOccurrence(baseStart, baseEnd, "weekly"); !ok || !s.Equal(baseStart.AddDate(0, 0, 7)) {
		t.Fatalf("weekly mismatch: %v %v", s, ok)
	}
	if s, _, ok := NextOccurrence(baseStart, baseEnd, "monthly"); !ok || !s.Equal(baseStart.AddDate(0, 1, 0)) {
		t.Fatalf("monthly mismatch: %v %v", s, ok)
	}
	if _, _, ok := NextOccurrence(baseStart, baseEnd, "none"); ok {
		t.Fatal("expected none to return ok=false")
	}
}

func TestFormatProtocolBody(t *testing.T) {
	s := time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)
	e := time.Date(2026, 11, 24, 11, 0, 0, 0, time.UTC)
	body := FormatProtocolBody("Планёрка", "Зал 2", "Повестка", s, e, ProtocolDraft{
		Participants: []Participant{{UserID: "u-1", Name: "Иванов И.И.", Department: "ИТ"}},
		Items: []Item{{
			Text:           "Обновить сервер",
			Decision:       "Согласовано",
			Importance:     "повышенная",
			AssigneeUserID: "u-2",
			AssigneeName:   "Петров П.П.",
			DueAt:          "2026-11-30",
		}},
	})
	for _, want := range []string{"Совещание: Планёрка", "Место: Зал 2", "Иванов И.И. (ИТ)", "1. Обновить сервер [важность: повышенная] — Решение: Согласовано (Исполнитель: Петров П.П., срок: 2026-11-30)"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q in body:\n%s", want, body)
		}
	}
}
