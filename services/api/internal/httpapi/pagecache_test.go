package httpapi

import (
	"sync"
	"testing"
	"time"
)

func TestPageCacheServesUntilTTLAndForgetsUser(t *testing.T) {
	cache := newPageCache(time.Hour)
	cache.set("user-a\norg\ndocs\nlimit=20", []byte(`{"items":[]}`))
	cache.set("user-a\norg\nsummary", []byte(`{"to_me":1}`))
	cache.set("user-b\norg\ndocs\nlimit=20", []byte(`{"items":[1]}`))

	if body, ok := cache.get("user-a\norg\ndocs\nlimit=20"); !ok || string(body) != `{"items":[]}` {
		t.Fatalf("cached page = %q ok=%v", body, ok)
	}
	cache.forget("user-a")
	if _, ok := cache.get("user-a\norg\nsummary"); ok {
		t.Fatal("author lists must disappear on forget")
	}
	if body, ok := cache.get("user-b\norg\ndocs\nlimit=20"); !ok || string(body) != `{"items":[1]}` {
		t.Fatalf("other employee must stay cached, got %q ok=%v", body, ok)
	}
	cache.set(routeCacheKey, []byte(`{"items":[]}`))
	cache.forget("user-b")
	if _, ok := cache.get(routeCacheKey); !ok {
		t.Fatal("shared route cache must survive a personal forget")
	}
	cache.drop(routeCacheKey)
	if _, ok := cache.get(routeCacheKey); ok {
		t.Fatal("route cache must drop after a template save")
	}
}

func TestPageCacheExpires(t *testing.T) {
	cache := newPageCache(20 * time.Millisecond)
	cache.set("user\norg\nsummary", []byte(`{"ok":true}`))
	time.Sleep(40 * time.Millisecond)
	if _, ok := cache.get("user\norg\nsummary"); ok {
		t.Fatal("expired page must miss")
	}
}

func TestPageCacheLoadRunsOnce(t *testing.T) {
	cache := newPageCache(time.Minute)
	var calls sync.WaitGroup
	var n int
	var mu sync.Mutex
	calls.Add(8)
	for i := 0; i < 8; i++ {
		go func() {
			defer calls.Done()
			_, _ = cache.load("user\norg\nsummary", func() ([]byte, error) {
				mu.Lock()
				n++
				mu.Unlock()
				time.Sleep(30 * time.Millisecond)
				return []byte(`{"ok":true}`), nil
			})
		}()
	}
	calls.Wait()
	if n != 1 {
		t.Fatalf("parallel misses ran fn %d times", n)
	}
}
