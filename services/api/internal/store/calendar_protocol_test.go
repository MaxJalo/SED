package store

import (
	"encoding/json"
	"testing"
)

func TestNormalizeMeetingPayload(t *testing.T) {
	clerk := Actor{UserID: "u-clerk", Roles: []string{"clerk"}}
	employee := Actor{UserID: "u-emp", Roles: []string{"employee"}}

	// 1. Clerk can set watch_user_ids; importance defaults to обычная.
	repeat, draftJSON, watchJSON, err := normalizeMeetingPayload(clerk, CalendarEventInput{
		RepeatRule:   "weekly",
		WatchUserIDs: []string{"u-1", "u-2", "u-1"},
		ProtocolDraft: &MeetingProtocolDraft{
			Participants: []MeetingProtocolParticipant{{UserID: "u-p1", Name: "Петров"}},
			Items:        []MeetingProtocolItem{{Text: "Утвердить план", Decision: "Утвердить"}},
		},
	}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repeat != "weekly" {
		t.Fatalf("expected repeat=weekly, got %q", repeat)
	}
	var watch []string
	if err := json.Unmarshal(watchJSON, &watch); err != nil || len(watch) != 2 {
		t.Fatalf("expected 2 deduplicated watch_user_ids, got %s (%v)", string(watchJSON), err)
	}
	var draft MeetingProtocolDraft
	if err := json.Unmarshal(draftJSON, &draft); err != nil || len(draft.Items) != 1 || draft.Items[0].Importance != "обычная" {
		t.Fatalf("expected default importance обычная, got %s", string(draftJSON))
	}

	// 2. Non-clerk preserves existing watch_user_ids and cannot overwrite them.
	_, _, watchJSON2, err := normalizeMeetingPayload(employee, CalendarEventInput{
		WatchUserIDs: []string{"u-hack"},
		ProtocolDraft: &MeetingProtocolDraft{
			Items: []MeetingProtocolItem{{Text: "Пункт", Importance: "немедленная"}},
		},
	}, []string{"u-existing"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var watch2 []string
	if err := json.Unmarshal(watchJSON2, &watch2); err != nil || len(watch2) != 1 || watch2[0] != "u-existing" {
		t.Fatalf("expected existing watch_user_ids preserved, got %s", string(watchJSON2))
	}

	// 3. Invalid repeat_rule or importance returns ErrInvalid.
	if _, _, _, err := normalizeMeetingPayload(clerk, CalendarEventInput{RepeatRule: "yearly"}, nil); err == nil {
		t.Fatal("expected error for invalid repeat_rule")
	}
	if _, _, _, err := normalizeMeetingPayload(clerk, CalendarEventInput{
		ProtocolDraft: &MeetingProtocolDraft{Items: []MeetingProtocolItem{{Text: "x", Importance: "критичная"}}},
	}, nil); err == nil {
		t.Fatal("expected error for invalid importance")
	}
}
