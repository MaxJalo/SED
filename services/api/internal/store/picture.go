package store

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

type ProjectResource struct {
	PersonName string  `json:"person_name"`
	Hours      float64 `json:"hours"`
	Money      float64 `json:"money"`
}

type ProjectCard struct {
	ID            string            `json:"id"`
	Title         string            `json:"title"`
	IsMiniproject bool              `json:"is_miniproject"`
	Resources     []ProjectResource `json:"resources"`
	Checklist     []ChecklistItem   `json:"checklist"`
}

type ChecklistMark struct {
	Code string `json:"code"`
	Done bool   `json:"done"`
}

type ChecklistItem struct {
	Code     string `json:"code"`
	Phase    string `json:"phase"`
	Position int    `json:"position"`
	Title    string `json:"title"`
	Done     bool   `json:"done"`
}

type ProjectCardInput struct {
	Title         string            `json:"title"`
	IsMiniproject bool              `json:"is_miniproject"`
	Resources     []ProjectResource `json:"resources"`
	Checklist     []ChecklistMark   `json:"checklist"`
}

func (s *Store) ListProjectCards(ctx context.Context, actor Actor) ([]ProjectCard, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id::text, title, is_miniproject
		FROM project_cards
		WHERE organization_code = $1
		ORDER BY created_at DESC
		LIMIT 100
	`, actor.OrganizationCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cards []ProjectCard
	for rows.Next() {
		var card ProjectCard
		if err := rows.Scan(&card.ID, &card.Title, &card.IsMiniproject); err != nil {
			return nil, err
		}
		card.Resources = []ProjectResource{}
		cards = append(cards, card)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if cards == nil {
		cards = []ProjectCard{}
	}
	for i := range cards {
		res, err := s.listProjectResources(ctx, cards[i].ID)
		if err != nil {
			return nil, err
		}
		cards[i].Resources = res
	}
	return cards, nil
}

func (s *Store) listProjectResources(ctx context.Context, cardID string) ([]ProjectResource, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT person_name, hours::float8, money::float8
		FROM project_resources
		WHERE card_id = $1::uuid
		ORDER BY person_name
	`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProjectResource{}
	for rows.Next() {
		var item ProjectResource
		if err := rows.Scan(&item.PersonName, &item.Hours, &item.Money); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) CreateProjectCard(ctx context.Context, actor Actor, in ProjectCardInput) (ProjectCard, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return ProjectCard{}, fmt.Errorf("%w: укажите название карточки проекта", ErrInvalid)
	}
	if !actor.CanCreateType("график_запуска") {
		return ProjectCard{}, ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ProjectCard{}, err
	}
	defer tx.Rollback(ctx)
	var id string
	if err := tx.QueryRow(ctx, `
		INSERT INTO project_cards (organization_code, title, is_miniproject, created_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id::text
	`, actor.OrganizationCode, title, in.IsMiniproject, actor.UserID).Scan(&id); err != nil {
		return ProjectCard{}, err
	}
	resources := []ProjectResource{}
	for _, item := range in.Resources {
		name := strings.TrimSpace(item.PersonName)
		if name == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO project_resources (card_id, person_name, hours, money)
			VALUES ($1::uuid, $2, $3, $4)
		`, id, name, item.Hours, item.Money); err != nil {
			return ProjectCard{}, err
		}
		resources = append(resources, ProjectResource{PersonName: name, Hours: item.Hours, Money: item.Money})
	}
	for _, mark := range in.Checklist {
		code := strings.TrimSpace(mark.Code)
		if code == "" || !mark.Done {
			continue
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO project_checklist_marks (card_id, item_code, done)
			SELECT $1::uuid, code, true
			FROM project_checklist_items
			WHERE code = $2
			ON CONFLICT (card_id, item_code) DO UPDATE SET done = true
		`, id, code)
		if err != nil {
			return ProjectCard{}, err
		}
		if tag.RowsAffected() == 0 {
			return ProjectCard{}, fmt.Errorf("%w: неизвестный пункт чек-листа %s", ErrInvalid, code)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return ProjectCard{}, err
	}
	card, err := s.GetProjectCard(ctx, actor, id)
	if err != nil {
		return ProjectCard{}, err
	}
	card.Resources = resources
	return card, nil
}

func (s *Store) ProjectChecklist(ctx context.Context) ([]ChecklistItem, error) {
	return s.checklistForCard(ctx, "")
}

func (s *Store) GetProjectCard(ctx context.Context, actor Actor, id string) (ProjectCard, error) {
	var card ProjectCard
	err := s.pool.QueryRow(ctx, `
		SELECT id::text, title, is_miniproject
		FROM project_cards
		WHERE id = $1::uuid AND organization_code = $2
	`, id, actor.OrganizationCode).Scan(&card.ID, &card.Title, &card.IsMiniproject)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ProjectCard{}, ErrNotFound
		}
		return ProjectCard{}, err
	}
	res, err := s.listProjectResources(ctx, card.ID)
	if err != nil {
		return ProjectCard{}, err
	}
	items, err := s.checklistForCard(ctx, card.ID)
	if err != nil {
		return ProjectCard{}, err
	}
	card.Resources = res
	card.Checklist = items
	return card, nil
}

func (s *Store) SetProjectChecklist(ctx context.Context, actor Actor, cardID, code string, done bool) (ProjectCard, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return ProjectCard{}, fmt.Errorf("%w: не указан пункт чек-листа", ErrInvalid)
	}
	var org string
	err := s.pool.QueryRow(ctx, `SELECT organization_code FROM project_cards WHERE id = $1::uuid`, cardID).Scan(&org)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ProjectCard{}, ErrNotFound
		}
		return ProjectCard{}, err
	}
	if org != actor.OrganizationCode {
		return ProjectCard{}, ErrForbidden
	}
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO project_checklist_marks (card_id, item_code, done)
		SELECT $1::uuid, code, $3
		FROM project_checklist_items
		WHERE code = $2
		ON CONFLICT (card_id, item_code) DO UPDATE SET done = EXCLUDED.done
	`, cardID, code, done)
	if err != nil {
		return ProjectCard{}, err
	}
	if tag.RowsAffected() == 0 {
		return ProjectCard{}, fmt.Errorf("%w: неизвестный пункт чек-листа", ErrInvalid)
	}
	return s.GetProjectCard(ctx, actor, cardID)
}

func (s *Store) checklistForCard(ctx context.Context, cardID string) ([]ChecklistItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.code, i.phase, i.position, i.title, COALESCE(m.done, false)
		FROM project_checklist_items i
		LEFT JOIN project_checklist_marks m ON m.item_code = i.code AND m.card_id = NULLIF($1, '')::uuid
		ORDER BY i.phase, i.position
	`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChecklistItem{}
	for rows.Next() {
		var item ChecklistItem
		if err := rows.Scan(&item.Code, &item.Phase, &item.Position, &item.Title, &item.Done); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
