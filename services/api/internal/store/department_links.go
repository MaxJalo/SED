package store

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

type DepartmentLink struct {
	DepartmentCode string `json:"department_code"`
	ParentCode     string `json:"parent_code"`
}

func (a Actor) canArrangeDepartments() bool {
	return a.has("admin") || a.hasContour(HRContourDomain, ContourLevelLead)
}

func departmentCodeOK(code string) bool {
	n := utf8.RuneCountInString(code)
	return n > 0 && n <= 300
}

func departmentLinkCycles(links map[string]string, child, parent string) bool {
	if child == "" || parent == "" || child == parent {
		return true
	}
	seen := map[string]struct{}{}
	for cursor := parent; cursor != ""; cursor = links[cursor] {
		if cursor == child {
			return true
		}
		if _, ok := seen[cursor]; ok {
			return true
		}
		seen[cursor] = struct{}{}
	}
	return false
}

func (s *Store) ListDepartmentLinks(ctx context.Context, actor Actor) ([]DepartmentLink, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT department_code, parent_code
		FROM department_links
		WHERE organization_code = $1
		ORDER BY department_code
	`, actor.OrganizationCode)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DepartmentLink{}
	for rows.Next() {
		var item DepartmentLink
		if err := rows.Scan(&item.DepartmentCode, &item.ParentCode); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Store) SaveDepartmentLink(ctx context.Context, actor Actor, child, parent string) error {
	if !actor.canArrangeDepartments() {
		return fmt.Errorf("%w: связывать отделы может администратор документооборота или служба персонала", ErrForbidden)
	}
	child = strings.TrimSpace(child)
	parent = strings.TrimSpace(parent)
	if child == "" || parent == "" || child == parent {
		return fmt.Errorf("%w: укажите два разных отдела", ErrInvalid)
	}
	if !departmentCodeOK(child) || !departmentCodeOK(parent) {
		return fmt.Errorf("%w: слишком длинный код отдела", ErrInvalid)
	}
	links := map[string]string{}
	rows, err := s.pool.Query(ctx, `
		SELECT department_code, parent_code
		FROM department_links
		WHERE organization_code = $1
	`, actor.OrganizationCode)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var code, parentCode string
		if err := rows.Scan(&code, &parentCode); err != nil {
			return err
		}
		links[code] = parentCode
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if departmentLinkCycles(links, child, parent) {
		return fmt.Errorf("%w: отдел нельзя подчинить своему подотделу", ErrInvalid)
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO department_links (organization_code, department_code, parent_code, updated_by)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (organization_code, department_code)
		DO UPDATE SET parent_code = EXCLUDED.parent_code, updated_by = EXCLUDED.updated_by, updated_at = now()
	`, actor.OrganizationCode, child, parent, actor.UserID)
	return err
}
