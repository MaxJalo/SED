package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type Principal struct {
	UserID               string   `json:"user_id"`
	FullName             string   `json:"full_name"`
	Position             string   `json:"position"`
	DepartmentCode       string   `json:"department_code"`
	DepartmentName       string   `json:"department_name"`
	DepartmentParentCode string   `json:"department_parent_code,omitempty"`
	OrganizationCode     string   `json:"organization_code"`
	ManagerID            string   `json:"manager_id"`
	TopManagerID         string   `json:"top_manager_id"`
	Roles                []string `json:"roles"`
	HasPOA               bool     `json:"has_power_of_attorney"`
}

func (p Principal) Has(role string) bool {
	for _, item := range p.Roles {
		if item == role {
			return true
		}
	}
	return false
}

func (p Principal) CanCreate() bool {
	return p.Has("write") || p.Has("edit") || p.Has("author") || p.Has("clerk") || p.Has("manager")
}

func (p Principal) CanRegister() bool {
	return p.Has("edit") || p.Has("clerk")
}

func (p Principal) CanReadOrg() bool {
	return p.Has("read") || p.Has("edit") || p.Has("clerk") || p.Has("admin") || p.Has("controller") || p.Has("manager")
}

func (p Principal) CanPause() bool {
	return p.Has("edit") || p.Has("clerk") || p.Has("admin")
}

type cachedPrincipal struct {
	val Principal
	exp time.Time
}

type Client struct {
	base string
	http *http.Client

	meMu    sync.RWMutex
	meCache map[string]cachedPrincipal

	dirMu    sync.RWMutex
	dirCache []Principal
	dirExp   time.Time
}

func New(base string) *Client {
	return &Client{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{
			Timeout: 5 * time.Second,
			Transport: &http.Transport{
				DialContext:         (&net.Dialer{Timeout: 3 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
				MaxIdleConns:        256,
				MaxIdleConnsPerHost: 256,
				IdleConnTimeout:     60 * time.Second,
			},
		},
		meCache: make(map[string]cachedPrincipal, 1024),
	}
}

func (c *Client) Me(ctx context.Context, token string) (Principal, error) {
	now := time.Now()
	c.meMu.RLock()
	if item, ok := c.meCache[token]; ok && now.Before(item.exp) {
		c.meMu.RUnlock()
		return item.val, nil
	}
	c.meMu.RUnlock()

	var principal Principal
	if err := c.get(ctx, token, "/api/v1/auth/me", &principal); err != nil {
		return Principal{}, err
	}

	c.meMu.Lock()
	if len(c.meCache) > 20000 {
		for k, v := range c.meCache {
			if !now.Before(v.exp) {
				delete(c.meCache, k)
			}
		}
		if len(c.meCache) > 20000 {
			c.meCache = make(map[string]cachedPrincipal, 1024)
		}
	}
	c.meCache[token] = cachedPrincipal{val: principal, exp: now.Add(5 * time.Minute)}
	c.meMu.Unlock()
	return principal, nil
}

type OrgUnit struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ParentID string `json:"parent_id"`
	HeadFIO  string `json:"head_fio"`
}

type OrgMember struct {
	UserID   string `json:"user_id"`
	FIO      string `json:"fio"`
	Position string `json:"position"`
	UnitID   string `json:"unit_id"`
}

type OrgMap struct {
	Units   []OrgUnit   `json:"units"`
	Members []OrgMember `json:"members"`
}

func (c *Client) OrgMap(ctx context.Context, token string) (OrgMap, error) {
	var body OrgMap
	if err := c.get(ctx, token, "/api/v1/auth/org-map", &body); err != nil {
		return OrgMap{}, err
	}
	return body, nil
}

func (c *Client) Directory(ctx context.Context, token string) ([]Principal, error) {
	now := time.Now()
	c.dirMu.RLock()
	if len(c.dirCache) > 0 && now.Before(c.dirExp) {
		out := c.dirCache
		c.dirMu.RUnlock()
		return out, nil
	}
	c.dirMu.RUnlock()

	c.dirMu.Lock()
	defer c.dirMu.Unlock()
	if len(c.dirCache) > 0 && time.Now().Before(c.dirExp) {
		return c.dirCache, nil
	}
	var body struct {
		Items []Principal `json:"items"`
	}
	if err := c.get(ctx, token, "/api/v1/auth/directory", &body); err != nil {
		return nil, err
	}
	c.dirCache = body.Items
	c.dirExp = time.Now().Add(5 * time.Minute)
	return body.Items, nil
}

func (c *Client) get(ctx context.Context, token, path string, dest any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("сервис входа недоступен")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("сервис входа ответил %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(dest); err != nil {
		return fmt.Errorf("не разобран ответ сервиса входа")
	}
	return nil
}

var ErrUnauthorized = fmt.Errorf("сессия не подтверждена")
