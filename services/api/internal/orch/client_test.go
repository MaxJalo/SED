package orch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestListNotificationsStaysQuietAfterFailure(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer srv.Close()

	client := New(srv.URL)
	if _, err := client.ListNotifications(context.Background(), "user-1"); err == nil {
		t.Fatal("first failure must surface")
	}
	start := time.Now()
	items, err := client.ListNotifications(context.Background(), "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("quiet list = %#v", items)
	}
	if time.Since(start) > 200*time.Millisecond {
		t.Fatalf("quiet period took %s", time.Since(start))
	}
	if hits.Load() != 1 {
		t.Fatalf("orchestrator hits = %d", hits.Load())
	}
}
