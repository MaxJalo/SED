package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

const projectCardSpawn = "project_card"

func spawnAffirmed(ctx context.Context, tx pgx.Tx, actor Actor, source Document, stepID string, colleagues []Colleague) ([]Effect, error) {
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT COALESCE(spawns, '[]'::jsonb) FROM route_steps WHERE id = $1::uuid`, stepID).Scan(&raw); err != nil {
		return nil, err
	}
	var rows []RouteSpawn
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &rows); err != nil {
			return nil, err
		}
	}
	if len(rows) == 0 {
		return nil, nil
	}
	cardID := ""
	for _, row := range rows {
		if row.Target != projectCardSpawn {
			continue
		}
		title := strings.TrimSpace(source.Title)
		if title == "" {
			title = "Проект"
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO project_cards (organization_code, title, is_miniproject, created_by)
			VALUES ($1, $2, false, $3)
			RETURNING id::text
		`, source.OrganizationCode, title, row.AuthorUserID).Scan(&cardID); err != nil {
			return nil, err
		}
		break
	}
	if cardID == "" {
		cardID = projectCardOn(source)
	}
	var effects []Effect
	for _, row := range rows {
		if row.Target == projectCardSpawn {
			continue
		}
		spawned, err := openSpawnedDocument(ctx, tx, actor, source, row, cardID, colleagues)
		if err != nil {
			return nil, err
		}
		effects = append(effects, spawned...)
	}
	return effects, nil
}

func projectCardOn(doc Document) string {
	picture, _ := doc.ProtocolData["picture"].(map[string]any)
	if picture == nil {
		return ""
	}
	id, _ := picture["project_card_id"].(string)
	return id
}

func openSpawnedDocument(ctx context.Context, tx pgx.Tx, actor Actor, source Document, row RouteSpawn, cardID string, colleagues []Colleague) ([]Effect, error) {
	author := strings.TrimSpace(row.AuthorUserID)
	if author == "" {
		return nil, fmt.Errorf("%w: строка создаваемого документа сохраняется только вместе с сотрудником", ErrInvalid)
	}
	var typeName string
	if err := tx.QueryRow(ctx, `SELECT name FROM document_types WHERE code = $1`, row.Target).Scan(&typeName); err != nil {
		return nil, fmt.Errorf("%w: неизвестный вид для создания %s", ErrInvalid, row.Target)
	}
	title := strings.TrimSpace(source.Title)
	if title == "" {
		title = typeName
	}
	domain := "общий"
	if IsProjectType(row.Target) {
		domain = ProjectContourDomain
	}
	picture := map[string]any{}
	if cardID != "" {
		picture["project_card_id"] = cardID
	}
	proto, err := json.Marshal(map[string]any{"picture": picture})
	if err != nil {
		return nil, err
	}
	var docID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO documents (
			id, type_id, organization_code, status, importance, title, author_user_id, business_domain, protocol_data
		)
		SELECT gen_random_uuid(), id, $2, 'Черновик', 'обычная', $3, $4, $5, $6::jsonb
		FROM document_types WHERE code = $1
		RETURNING id::text
	`, row.Target, source.OrganizationCode, title, author, domain, proto).Scan(&docID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO document_links (id, from_document_id, to_document_id, link_type, created_by)
		VALUES (gen_random_uuid(), $1::uuid, $2::uuid, 'основание', $3)
	`, source.ID, docID, actor.UserID); err != nil {
		return nil, err
	}
	if err := cloneDraftRouteOnCreate(ctx, tx, docID, row.Target, author, "", colleagues); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE routes SET status = 'идёт' WHERE document_id = $1::uuid`, docID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE route_steps
		SET assignee_user_id = $2
		WHERE route_id = (SELECT route_instance_id FROM documents WHERE id = $1::uuid)
		  AND order_no = (
			SELECT MIN(order_no) FROM route_steps
			WHERE route_id = (SELECT route_instance_id FROM documents WHERE id = $1::uuid)
		  )
	`, docID, author); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE documents SET route_started = true, updated_at = now() WHERE id = $1::uuid
	`, docID); err != nil {
		return nil, err
	}
	var versionID string
	if err := tx.QueryRow(ctx, `
		INSERT INTO document_versions (id, document_id, number, created_by)
		VALUES (gen_random_uuid(), $1::uuid, 1, $2)
		RETURNING id::text
	`, docID, author).Scan(&versionID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE documents SET current_version_id = $2::uuid WHERE id = $1::uuid`, docID, versionID); err != nil {
		return nil, err
	}
	var routeID string
	if err := tx.QueryRow(ctx, `SELECT route_instance_id::text FROM documents WHERE id = $1::uuid`, docID).Scan(&routeID); err != nil {
		return nil, err
	}
	var first int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MIN(order_no), 0) FROM route_steps WHERE route_id = $1::uuid`, routeID).Scan(&first); err != nil {
		return nil, err
	}
	child := Document{
		ID: docID, TypeCode: row.Target, Title: title, Status: "Черновик",
		OrganizationCode: source.OrganizationCode, AuthorUserID: author, Importance: "обычная",
		RouteInstanceID: &routeID, VersionID: versionID, ProtocolData: map[string]any{"picture": picture},
	}
	effects, err := openOrder(ctx, tx, child, colleagues, first)
	if err != nil {
		return nil, err
	}
	if err := writeAudit(ctx, tx, docID, actor.UserID, "переход", "", child.Status, "создан утверждением"); err != nil {
		return nil, err
	}
	return effects, nil
}
