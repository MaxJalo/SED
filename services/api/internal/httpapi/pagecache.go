package httpapi

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Maxjalo/SED/services/api/internal/store"
)

// pageCache держит уже отфильтрованные страницы реестра и сводку.
// Срок один на обе. READ_CACHE_TTL=0 выключает кэш без миграции.
type pageCache struct {
	ttl     time.Duration
	mu      sync.Mutex
	entries map[string]pageEntry
	flight  map[string]*pageFlight
}

type pageEntry struct {
	body  []byte
	until time.Time
}

type pageFlight struct {
	done chan struct{}
	body []byte
	err  error
}

func readCacheTTL() time.Duration {
	raw := os.Getenv("READ_CACHE_TTL")
	if raw == "" {
		return 60 * time.Second
	}
	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds <= 0 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}

func newPageCacheFromEnv() *pageCache {
	return newPageCache(readCacheTTL())
}

func newPageCache(ttl time.Duration) *pageCache {
	if ttl <= 0 {
		return nil
	}
	return &pageCache{
		ttl:     ttl,
		entries: map[string]pageEntry{},
		flight:  map[string]*pageFlight{},
	}
}

func (c *pageCache) get(key string) ([]byte, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fresh(key)
}

func (c *pageCache) fresh(key string) ([]byte, bool) {
	item, ok := c.entries[key]
	if !ok {
		return nil, false
	}
	if time.Now().After(item.until) {
		delete(c.entries, key)
		return nil, false
	}
	return item.body, true
}

func (c *pageCache) set(key string, body []byte) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.entries[key] = pageEntry{body: append([]byte(nil), body...), until: time.Now().Add(c.ttl)}
	c.mu.Unlock()
}

func (c *pageCache) drop(key string) {
	if c == nil || key == "" {
		return
	}
	c.mu.Lock()
	delete(c.entries, key)
	c.mu.Unlock()
}

func (c *pageCache) forget(userID string) {
	if c == nil || userID == "" {
		return
	}
	prefix := userID + "\n"
	c.mu.Lock()
	for key := range c.entries {
		if strings.HasPrefix(key, prefix) {
			delete(c.entries, key)
		}
	}
	c.mu.Unlock()
}

// load runs fn once per key while the entry is missing. Parallel callers of the same key wait for that one result.
func (c *pageCache) load(key string, fn func() ([]byte, error)) ([]byte, error) {
	if c == nil {
		return fn()
	}
	c.mu.Lock()
	if body, ok := c.fresh(key); ok {
		c.mu.Unlock()
		return body, nil
	}
	if wait, ok := c.flight[key]; ok {
		c.mu.Unlock()
		<-wait.done
		return wait.body, wait.err
	}
	wait := &pageFlight{done: make(chan struct{})}
	c.flight[key] = wait
	c.mu.Unlock()

	defer func() {
		if rec := recover(); rec != nil {
			wait.err = errors.New("сбой чтения страницы")
		}
		c.mu.Lock()
		delete(c.flight, key)
		select {
		case <-wait.done:
		default:
			close(wait.done)
		}
		c.mu.Unlock()
	}()

	body, err := fn()
	if err == nil {
		c.set(key, body)
	}
	c.mu.Lock()
	wait.body, wait.err = body, err
	c.mu.Unlock()
	return body, err
}

type actorCache struct {
	ttl     time.Duration
	mu      sync.Mutex
	entries map[string]actorEntry
	flight  map[string]*actorFlight
}

type actorEntry struct {
	actor store.Actor
	until time.Time
}

type actorFlight struct {
	done  chan struct{}
	actor store.Actor
	err   error
}

func newActorCacheFromEnv() *actorCache {
	ttl := readCacheTTL()
	if ttl <= 0 {
		return nil
	}
	return &actorCache{
		ttl:     ttl,
		entries: map[string]actorEntry{},
		flight:  map[string]*actorFlight{},
	}
}

func (c *actorCache) get(userID string) (store.Actor, bool) {
	if c == nil {
		return store.Actor{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	item, ok := c.entries[userID]
	if !ok || time.Now().After(item.until) {
		delete(c.entries, userID)
		return store.Actor{}, false
	}
	return item.actor, true
}

func (c *actorCache) forget(userID string) {
	if c == nil || userID == "" {
		return
	}
	c.mu.Lock()
	delete(c.entries, userID)
	c.mu.Unlock()
}

func (c *actorCache) load(userID string, fn func() (store.Actor, error)) (store.Actor, error) {
	if c == nil {
		return fn()
	}
	if actor, ok := c.get(userID); ok {
		return actor, nil
	}
	c.mu.Lock()
	if item, ok := c.entries[userID]; ok && time.Now().Before(item.until) {
		c.mu.Unlock()
		return item.actor, nil
	}
	if wait, ok := c.flight[userID]; ok {
		c.mu.Unlock()
		<-wait.done
		return wait.actor, wait.err
	}
	wait := &actorFlight{done: make(chan struct{})}
	c.flight[userID] = wait
	c.mu.Unlock()
	defer func() {
		if rec := recover(); rec != nil {
			wait.err = errors.New("сбой чтения прав")
		}
		c.mu.Lock()
		delete(c.flight, userID)
		select {
		case <-wait.done:
		default:
			close(wait.done)
		}
		c.mu.Unlock()
	}()

	actor, err := fn()
	c.mu.Lock()
	if err == nil {
		c.entries[userID] = actorEntry{actor: actor, until: time.Now().Add(c.ttl)}
	}
	wait.actor, wait.err = actor, err
	c.mu.Unlock()
	return actor, err
}
