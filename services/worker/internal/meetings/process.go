package meetings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Participant struct {
	UserID     string `json:"user_id"`
	Name       string `json:"name,omitempty"`
	Department string `json:"department,omitempty"`
}

type Item struct {
	Text           string `json:"text"`
	Decision       string `json:"decision,omitempty"`
	Importance     string `json:"importance,omitempty"`
	AssigneeUserID string `json:"assignee_user_id,omitempty"`
	AssigneeName   string `json:"assignee_name,omitempty"`
	DueAt          string `json:"due_at,omitempty"`
}

type ProtocolDraft struct {
	Participants []Participant `json:"participants,omitempty"`
	Items        []Item        `json:"items,omitempty"`
}

// NextOccurrence computes the next start and end timestamps for a repeating meeting.
func NextOccurrence(starts, ends time.Time, repeatRule string) (time.Time, time.Time, bool) {
	switch repeatRule {
	case "daily":
		return starts.AddDate(0, 0, 1), ends.AddDate(0, 0, 1), true
	case "weekly":
		return starts.AddDate(0, 0, 7), ends.AddDate(0, 0, 7), true
	case "monthly":
		return starts.AddDate(0, 1, 0), ends.AddDate(0, 1, 0), true
	default:
		return time.Time{}, time.Time{}, false
	}
}

// FormatProtocolBody renders the meeting blank into the protocol document body.
func FormatProtocolBody(title, place, note string, starts, ends time.Time, draft ProtocolDraft) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Совещание: %s\n", strings.TrimSpace(title))
	fmt.Fprintf(&b, "Время: %s — %s\n", starts.Local().Format("02.01.2006 15:04"), ends.Local().Format("15:04"))
	if strings.TrimSpace(place) != "" {
		fmt.Fprintf(&b, "Место: %s\n", strings.TrimSpace(place))
	}
	if len(draft.Participants) > 0 {
		names := make([]string, 0, len(draft.Participants))
		for _, p := range draft.Participants {
			name := strings.TrimSpace(p.Name)
			if name == "" {
				name = p.UserID
			}
			if strings.TrimSpace(p.Department) != "" {
				name += " (" + strings.TrimSpace(p.Department) + ")"
			}
			names = append(names, name)
		}
		fmt.Fprintf(&b, "Участники: %s\n", strings.Join(names, ", "))
	}
	if strings.TrimSpace(note) != "" {
		fmt.Fprintf(&b, "\nПовестка:\n%s\n", strings.TrimSpace(note))
	}
	if len(draft.Items) > 0 {
		b.WriteString("\nПункты протокола:\n")
		for idx, item := range draft.Items {
			imp := strings.TrimSpace(item.Importance)
			if imp == "" {
				imp = "обычная"
			}
			fmt.Fprintf(&b, "%d. %s [важность: %s]", idx+1, strings.TrimSpace(item.Text), imp)
			if strings.TrimSpace(item.Decision) != "" {
				fmt.Fprintf(&b, " — Решение: %s", strings.TrimSpace(item.Decision))
			}
			if strings.TrimSpace(item.AssigneeUserID) != "" {
				who := strings.TrimSpace(item.AssigneeName)
				if who == "" {
					who = item.AssigneeUserID
				}
				fmt.Fprintf(&b, " (Исполнитель: %s", who)
				if strings.TrimSpace(item.DueAt) != "" {
					fmt.Fprintf(&b, ", срок: %s", strings.TrimSpace(item.DueAt))
				}
				b.WriteString(")")
			}
			b.WriteByte('\n')
		}
	}
	return strings.TrimSpace(b.String())
}

// ProcessDue creates protocol documents, linked tasks, and next recurring meetings
// for meetings whose ends_at passed more than 24 hours ago.
func ProcessDue(ctx context.Context, pool *pgxpool.Pool) {
	rows, err := pool.Query(ctx, `
		SELECT id::text
		FROM calendar_events
		WHERE kind = 'meeting'
		  AND protocol_due_processed = false
		  AND ends_at <= now() - interval '24 hours'
		ORDER BY ends_at
		LIMIT 10
	`)
	if err != nil {
		log.Printf("meetings due query: %v", err)
		return
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			log.Printf("meetings due scan: %v", err)
			return
		}
		ids = append(ids, id)
	}
	rows.Close()

	for _, id := range ids {
		if err := processOne(ctx, pool, id); err != nil {
			log.Printf("meetings process %s: %v", id, err)
		}
	}
}

func processOne(ctx context.Context, pool *pgxpool.Pool, meetingID string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var (
		org, ownerID, organizerID, scope, title, note, place, repeatRule string
		startsAt, endsAt                                                 time.Time
		draftRaw, watchRaw                                               []byte
		protocolDocID, parentProtocolID                                  string
	)
	err = tx.QueryRow(ctx, `
		SELECT c.organization_code, c.owner_user_id, c.organizer_user_id, c.scope, c.title,
		       c.starts_at, c.ends_at, c.note, c.place, COALESCE(c.repeat_rule, 'none'),
		       COALESCE(c.protocol_draft, '{}'::jsonb), COALESCE(c.watch_user_ids, '[]'::jsonb),
		       COALESCE(c.protocol_document_id::text, ''),
		       COALESCE(p.protocol_document_id::text, '')
		FROM calendar_events c
		LEFT JOIN calendar_events p ON p.id = c.parent_meeting_id
		WHERE c.id = $1::uuid AND c.protocol_due_processed = false
		FOR UPDATE OF c SKIP LOCKED
	`, meetingID).Scan(
		&org, &ownerID, &organizerID, &scope, &title,
		&startsAt, &endsAt, &note, &place, &repeatRule,
		&draftRaw, &watchRaw, &protocolDocID, &parentProtocolID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if organizerID == "" {
		organizerID = ownerID
	}

	var draft ProtocolDraft
	_ = json.Unmarshal(draftRaw, &draft)

	if protocolDocID == "" {
		var protocolTypeID string
		if err := tx.QueryRow(ctx, `SELECT id::text FROM document_types WHERE code = 'протокол'`).Scan(&protocolTypeID); err != nil {
			return fmt.Errorf("lookup протокол type: %w", err)
		}
		body := FormatProtocolBody(title, place, note, startsAt, endsAt, draft)
		docTitle := "Протокол: " + strings.TrimSpace(title)
		protocolDocID, err = insertDraftDoc(ctx, tx, protocolTypeID, "общий", org, "обычная", docTitle, body, "", nil, organizerID)
		if err != nil {
			return fmt.Errorf("insert protocol: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE calendar_events SET protocol_document_id = $2::uuid WHERE id = $1::uuid`, meetingID, protocolDocID); err != nil {
			return err
		}
		if parentProtocolID != "" {
			if _, err := tx.Exec(ctx, `
				INSERT INTO document_links (id, from_document_id, to_document_id, link_type, created_by)
				VALUES (gen_random_uuid(), $1::uuid, $2::uuid, 'основание', $3)
			`, parentProtocolID, protocolDocID, organizerID); err != nil {
				return fmt.Errorf("link parent protocol: %w", err)
			}
		}

		var taskTypeID string
		for idx, item := range draft.Items {
			assignee := strings.TrimSpace(item.AssigneeUserID)
			if assignee == "" {
				continue
			}
			if taskTypeID == "" {
				if err := tx.QueryRow(ctx, `SELECT id::text FROM document_types WHERE code = 'поручение'`).Scan(&taskTypeID); err != nil {
					return fmt.Errorf("lookup поручение type: %w", err)
				}
			}
			imp := strings.TrimSpace(item.Importance)
			if imp != "повышенная" && imp != "немедленная" {
				imp = "обычная"
			}
			taskTitle := strings.TrimSpace(item.Text)
			if taskTitle == "" {
				taskTitle = fmt.Sprintf("Поручение по пункту %d (%s)", idx+1, title)
			}
			taskBody := fmt.Sprintf("Пункт %d: %s", idx+1, strings.TrimSpace(item.Text))
			if strings.TrimSpace(item.Decision) != "" {
				taskBody += "\nРешение: " + strings.TrimSpace(item.Decision)
			}
			var due *time.Time
			if strings.TrimSpace(item.DueAt) != "" {
				if parsed, pErr := time.Parse("2006-01-02", strings.TrimSpace(item.DueAt)); pErr == nil {
					due = &parsed
				}
			}
			taskID, err := insertDraftDoc(ctx, tx, taskTypeID, "общий", org, imp, taskTitle, taskBody, assignee, due, organizerID)
			if err != nil {
				return fmt.Errorf("insert task item %d: %w", idx+1, err)
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO document_links (id, from_document_id, to_document_id, link_type, created_by)
				VALUES (gen_random_uuid(), $1::uuid, $2::uuid, 'пункт_протокола', $3)
			`, protocolDocID, taskID, organizerID); err != nil {
				return fmt.Errorf("link task item %d: %w", idx+1, err)
			}
		}
	}

	if nextStart, nextEnd, ok := NextOccurrence(startsAt, endsAt, repeatRule); ok {
		var nextMeetingID string
		if err := tx.QueryRow(ctx, `
			INSERT INTO calendar_events (
				id, organization_code, owner_user_id, organizer_user_id, scope, kind, title,
				starts_at, ends_at, note, place, repeat_rule, protocol_draft, watch_user_ids, parent_meeting_id
			)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, 'meeting', $5, $6, $7, $8, $9, $10, $11::jsonb, $12::jsonb, $13::uuid)
			RETURNING id::text
		`, org, ownerID, organizerID, scope, title, nextStart, nextEnd, note, place, repeatRule, draftRaw, watchRaw, meetingID).Scan(&nextMeetingID); err != nil {
			return fmt.Errorf("insert next recurring meeting: %w", err)
		}
		if len(draft.Participants) > 0 {
			rows := make([]map[string]any, 0, len(draft.Participants))
			for _, p := range draft.Participants {
				rows = append(rows, map[string]any{
					"user_id":    p.UserID,
					"person":     p.Name,
					"department": p.Department,
					"role":       "participant",
				})
			}
			rowsJSON, _ := json.Marshal(rows)
			_, _ = tx.Exec(ctx, `
				INSERT INTO work_grids (owner_kind, owner_id, columns, rows, updated_by, updated_at)
				VALUES ('meeting', $1::uuid, '[]'::jsonb, $2::jsonb, $3, now())
				ON CONFLICT (owner_kind, owner_id) DO NOTHING
			`, nextMeetingID, rowsJSON, organizerID)
		}
	}

	if _, err := tx.Exec(ctx, `UPDATE calendar_events SET protocol_due_processed = true WHERE id = $1::uuid`, meetingID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func insertDraftDoc(ctx context.Context, tx pgx.Tx, typeID, domain, org, importance, title, body, addressee string, due *time.Time, authorID string) (string, error) {
	var docID string
	err := tx.QueryRow(ctx, `
		INSERT INTO documents (
			id, type_id, subtype_code, business_domain, organization_code, status, importance, title, body,
			addressee_user_id, addressee_department_code, counterparty_name, counterparty_inn, service_name,
			due_date, amount, author_user_id, customer_contract
		) VALUES (
			gen_random_uuid(), $1::uuid, '', $2, $3, 'Черновик', $4, $5, $6,
			$7, '', '', '', '',
			$8, NULL, $9, false
		) RETURNING id::text
	`, typeID, domain, org, importance, title, body, addressee, due, authorID).Scan(&docID)
	if err != nil {
		return "", err
	}
	var versionID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO document_versions (id, document_id, number, created_by)
		VALUES (gen_random_uuid(), $1::uuid, 1, $2) RETURNING id::text
	`, docID, authorID).Scan(&versionID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET current_version_id = $2::uuid WHERE id = $1::uuid`, docID, versionID); err != nil {
		return "", err
	}
	return docID, nil
}
