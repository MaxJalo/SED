package orch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const orchSilence = 30 * time.Second

type Client struct {
	base string
	http *http.Client

	mu          sync.Mutex
	silentUntil time.Time
}

func New(base string) *Client {
	return &Client{base: strings.TrimRight(base, "/"), http: &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ForceAttemptHTTP2:   true,
			MaxIdleConns:        10,
			IdleConnTimeout:     60 * time.Second,
			TLSHandshakeTimeout: time.Second,
		},
	}}
}

func (c *Client) Notify(ctx context.Context, recipient, title, documentID, taskID string) error {
	return c.NotifyRich(ctx, Notification{
		RecipientUserID:  recipient,
		Title:            title,
		Body:             "Вам поставлена задача по документу",
		SourceDocumentID: documentID,
		Kind:             "task",
		TaskID:           taskID,
	})
}

func (c *Client) MarkNotificationRead(ctx context.Context, id string) error {
	if c.base == "" || id == "" {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/api/v1/notifications/"+url.PathEscape(id)+"/read", nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("смежный контур ответил %d", resp.StatusCode)
	}
	return nil
}

type Notification struct {
	ID               string `json:"id,omitempty"`
	RecipientUserID  string `json:"recipient_user_id"`
	Title            string `json:"title"`
	Body             string `json:"body"`
	SourceDocumentID string `json:"source_document_id"`
	Kind             string `json:"kind,omitempty"`
	TaskID           string `json:"task_id,omitempty"`
	ProposedDueAt    string `json:"proposed_due_at,omitempty"`
	Reason           string `json:"reason,omitempty"`
	Read             bool   `json:"read,omitempty"`
	CreatedAt        string `json:"created_at,omitempty"`
}

func (c *Client) NotifyRich(ctx context.Context, note Notification) error {
	if note.Body == "" {
		note.Body = note.Title
	}
	return c.post(ctx, "/api/v1/notifications", note, nil)
}

func (c *Client) ListNotifications(ctx context.Context, recipient string) ([]Notification, error) {
	if c.base == "" || recipient == "" {
		return []Notification{}, nil
	}
	if c.silent() {
		return []Notification{}, nil
	}
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/v1/notifications?recipient_user_id="+url.QueryEscape(recipient), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if parent.Err() == nil {
			c.markSilent()
		}
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		c.markSilent()
		return nil, fmt.Errorf("смежный контур ответил %d", resp.StatusCode)
	}
	c.clearSilent()
	var out struct {
		Items []Notification `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if out.Items == nil {
		out.Items = []Notification{}
	}
	return out.Items, nil
}

func (c *Client) silent() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Before(c.silentUntil)
}

func (c *Client) markSilent() {
	c.mu.Lock()
	c.silentUntil = time.Now().Add(orchSilence)
	c.mu.Unlock()
}

func (c *Client) clearSilent() {
	c.mu.Lock()
	c.silentUntil = time.Time{}
	c.mu.Unlock()
}

func (c *Client) PlatformTask(ctx context.Context, author, assignee, title, documentID string, due time.Time) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	body := map[string]any{
		"author_user_id":     author,
		"assignee_user_id":   assignee,
		"title":              title,
		"description":        title,
		"source_document_id": documentID,
	}
	if !due.IsZero() {
		body["due_at"] = due
	}
	if err := c.post(ctx, "/api/v1/platform-tasks", body, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (c *Client) ExternalOrder(ctx context.Context, documentID, regNumber, authorID string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	err := c.post(ctx, "/api/v1/external-orders", map[string]string{
		"document_id":    documentID,
		"reg_number":     regNumber,
		"author_user_id": authorID,
	}, &out)
	return out.ID, err
}

func (c *Client) post(ctx context.Context, path string, payload any, dest any) error {
	if c.base == "" {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("смежный контур ответил %d", resp.StatusCode)
	}
	if dest != nil {
		return json.NewDecoder(resp.Body).Decode(dest)
	}
	return nil
}
