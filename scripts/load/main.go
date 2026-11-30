package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"math/rand"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type employee struct {
	UserID         string   `json:"user_id"`
	DepartmentCode string   `json:"department_code"`
	Roles          []string `json:"roles"`
	Token          string
	CanCreate      bool
}

func main() {
	base := flag.String("base", "http://127.0.0.1:8000", "API base")
	auth := flag.String("auth", "http://127.0.0.1:8091", "temp-auth base")
	rate := flag.Int("rate", 1000, "offered requests per second")
	dur := flag.Duration("duration", 5*time.Minute, "measurement window")
	abortAfter := flag.Duration("abort-after", 8*time.Second, "stop early when the run is already off target")
	mix := flag.String("mix", "basis", "basis or shift5: move 5% of requests from reads to writes")
	flag.Parse()
	if *mix != "basis" && *mix != "shift5" && *mix != "shift10" {
		fmt.Fprintf(os.Stderr, "mix must be basis, shift5 or shift10\n")
		os.Exit(1)
	}

	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DialContext:         (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			MaxIdleConns:        4000,
			MaxIdleConnsPerHost: 4000,
			IdleConnTimeout:     90 * time.Second,
			DisableCompression:  true,
		},
	}
	users, err := loadUsers(client, *auth)
	if err != nil {
		fmt.Fprintf(os.Stderr, "users: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("users=%d creators=%d rate=%d duration=%s mix=%s\n", len(users), countCreators(users), *rate, dur.String(), *mix)

	var seq atomic.Uint64
	docs := map[string][]string{}
	var docsMu sync.Mutex
	jobs := make(chan int)
	var wg sync.WaitGroup
	workers := *rate
	if workers > 2000 {
		workers = 2000
	}
	lat := make([]float64, 0, (*rate)*int(dur.Seconds())/2)
	var latMu sync.Mutex
	var okN, errN, c2, c4, c5, cnet atomic.Int64
	var firstErr atomic.Value

	record := func(ms float64, code int, id string) {
		switch {
		case code >= 200 && code < 300:
			okN.Add(1)
			c2.Add(1)
		case code >= 400 && code < 500:
			errN.Add(1)
			c4.Add(1)
		case code >= 500:
			errN.Add(1)
			c5.Add(1)
		default:
			errN.Add(1)
			cnet.Add(1)
		}
		latMu.Lock()
		lat = append(lat, ms)
		latMu.Unlock()
		_ = id
	}

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range jobs {
				n := seq.Add(1)
				u := users[int(n)%len(users)]
				t0 := time.Now()
				code, id, errBody := act(client, *base, u, n, docs, &docsMu, *mix)
				if id != "" {
					docsMu.Lock()
					if len(docs[u.UserID]) < 20 {
						docs[u.UserID] = append(docs[u.UserID], id)
					}
					docsMu.Unlock()
				}
				if code < 200 || code >= 300 {
					if firstErr.Load() == nil && errBody != "" {
						firstErr.Store(errBody)
					}
				}
				record(float64(time.Since(t0).Microseconds())/1000, code, id)
			}
		}()
	}

	start := time.Now()
	stopAt := start.Add(*dur)
	step := time.Second / time.Duration(*rate)
	var abort atomic.Bool
	go func() {
		report := time.NewTicker(2 * time.Second)
		defer report.Stop()
		for range report.C {
			elapsed := time.Since(start).Seconds()
			total := okN.Load() + errN.Load()
			p50, p95, p99 := snapshot(lat, &latMu)
			errText, _ := firstErr.Load().(string)
			fmt.Printf("t=%5.1fs done=%d rps=%5.0f err=%5.2f%% 2xx=%d 4xx=%d 5xx=%d net=%d p50=%6.0fms p95=%6.0fms p99=%6.0fms %s\n",
				elapsed, total, float64(total)/elapsed, pct(errN.Load(), total), c2.Load(), c4.Load(), c5.Load(), cnet.Load(), p50, p95, p99, errText)
			if elapsed >= abortAfter.Seconds() && (p50 > 500 || (total > 100 && float64(total)/elapsed < float64(*rate)*0.7)) {
				fmt.Printf("ABORT early: requests are off target\n")
				abort.Store(true)
				return
			}
		}
	}()
	sent := 0
	next := time.Now()
	for time.Now().Before(stopAt) && !abort.Load() {
		if now := time.Now(); now.Before(next) {
			time.Sleep(next.Sub(now))
		}
		jobs <- 1
		sent++
		next = next.Add(step)
	}
	aborted := abort.Load()
	close(jobs)
	wg.Wait()
	total := okN.Load() + errN.Load()
	elapsed := time.Since(start).Seconds()
	p50, p95, p99 := snapshot(lat, &latMu)
	errText, _ := firstErr.Load().(string)
	fmt.Printf("DONE sent=%d done=%d rps=%5.1f err=%5.2f%% 2xx=%d 4xx=%d 5xx=%d net=%d p50=%6.1fms p95=%6.1fms p99=%6.1fms aborted=%v %s\n",
		sent, total, float64(total)/elapsed, pct(errN.Load(), total), c2.Load(), c4.Load(), c5.Load(), cnet.Load(), p50, p95, p99, aborted, errText)
	if aborted || p95 >= 500 || p99 >= 1000 || float64(total)/elapsed < float64(*rate)*0.9 {
		os.Exit(2)
	}
}

func act(client *http.Client, base string, u employee, n uint64, docs map[string][]string, mu *sync.Mutex, mix string) (int, string, string) {
	switch mix {
	case "shift5":
		return actShift(client, base, u, n, docs, mu, 566, 820, 884)
	case "shift10":
		return actShift(client, base, u, n, docs, mu, 531, 770, 884)
	}
	roll := n % 100
	switch {
	case roll < 60:
		code, raw := doRaw(client, http.MethodGet, base+"/v1/documents?limit=20", u.Token, nil)
		return code, "", clip(raw)
	case roll < 87:
		code, raw := doRaw(client, http.MethodGet, base+"/v1/tasks/summary", u.Token, nil)
		return code, "", clip(raw)
	case roll < 97 && u.CanCreate:
		body, _ := json.Marshal(map[string]any{
			"type_code":                 "служебная_записка",
			"title":                     fmt.Sprintf("[LOAD] %d", n),
			"body":                      "[LOAD]",
			"addressee_department_code": u.DepartmentCode,
			"addressee_user_id":         u.UserID,
			"importance":                "обычная",
		})
		code, raw := doRaw(client, http.MethodPost, base+"/v1/documents", u.Token, body)
		if code < 200 || code >= 300 {
			return code, "", clip(raw)
		}
		var out struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(raw, &out)
		return code, out.ID, ""
	default:
		mu.Lock()
		own := docs[u.UserID]
		var id string
		if len(own) > 0 {
			id = own[int(n)%len(own)]
		}
		mu.Unlock()
		if id == "" {
			code, raw := doRaw(client, http.MethodGet, base+"/v1/tasks/summary", u.Token, nil)
			return code, "", clip(raw)
		}
		body, _ := json.Marshal(map[string]any{"body": "[LOAD] комментарий"})
		code, raw := doRaw(client, http.MethodPost, base+"/v1/documents/"+id+"/comments", u.Token, body)
		return code, "", clip(raw)
	}
}

func actShift(client *http.Client, base string, u employee, n uint64, docs map[string][]string, mu *sync.Mutex, registryTo, summaryTo, writeTo int) (int, string, string) {
	roll := int(n % 1000)
	switch {
	case roll < registryTo:
		code, raw := doRaw(client, http.MethodGet, base+"/v1/documents?limit=20", u.Token, nil)
		return code, "", clip(raw)
	case roll < summaryTo:
		code, raw := doRaw(client, http.MethodGet, base+"/v1/tasks/summary", u.Token, nil)
		return code, "", clip(raw)
	case roll < writeTo:
		if u.CanCreate {
			return createMemo(client, base, u, n)
		}
		return commentOrSummary(client, base, u, n, docs, mu)
	default:
		return commentOrSummary(client, base, u, n, docs, mu)
	}
}

func createMemo(client *http.Client, base string, u employee, n uint64) (int, string, string) {
	body, _ := json.Marshal(map[string]any{
		"type_code":                 "служебная_записка",
		"title":                     fmt.Sprintf("[LOAD] %d", n),
		"body":                      "[LOAD]",
		"addressee_department_code": u.DepartmentCode,
		"addressee_user_id":         u.UserID,
		"importance":                "обычная",
	})
	code, raw := doRaw(client, http.MethodPost, base+"/v1/documents", u.Token, body)
	if code < 200 || code >= 300 {
		return code, "", clip(raw)
	}
	var out struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &out)
	return code, out.ID, ""
}

func commentOrSummary(client *http.Client, base string, u employee, n uint64, docs map[string][]string, mu *sync.Mutex) (int, string, string) {
	mu.Lock()
	own := docs[u.UserID]
	var id string
	if len(own) > 0 {
		id = own[int(n)%len(own)]
	}
	mu.Unlock()
	if id == "" {
		code, raw := doRaw(client, http.MethodGet, base+"/v1/tasks/summary", u.Token, nil)
		return code, "", clip(raw)
	}
	body, _ := json.Marshal(map[string]any{"body": "[LOAD] комментарий"})
	code, raw := doRaw(client, http.MethodPost, base+"/v1/documents/"+id+"/comments", u.Token, body)
	return code, "", clip(raw)
}

func clip(raw []byte) string {
	if len(raw) > 180 {
		raw = raw[:180]
	}
	return string(raw)
}

func doRaw(client *http.Client, method, url, token string, body []byte) (int, []byte) {
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		return 0, nil
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", fmt.Sprintf("load-%d-%d", time.Now().UnixNano(), rand.Int63()))
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, raw
}

func loadUsers(client *http.Client, auth string) ([]employee, error) {
	resp, err := client.Get(auth + "/dev/directory")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var body struct {
		Items []employee `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	out := make([]employee, len(body.Items))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 32)
	var mu sync.Mutex
	for i, item := range body.Items {
		wg.Add(1)
		go func(i int, item employee) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			tok := token(client, auth, item.UserID)
			if tok == "" {
				return
			}
			item.Token = tok
			item.CanCreate = canCreate(item.Roles)
			mu.Lock()
			out[i] = item
			mu.Unlock()
		}(i, item)
	}
	wg.Wait()
	ready := out[:0]
	for _, u := range out {
		if u.Token != "" {
			ready = append(ready, u)
		}
	}
	if len(ready) == 0 {
		return nil, fmt.Errorf("no tokens")
	}
	return ready, nil
}

func token(client *http.Client, auth, userID string) string {
	raw, _ := json.Marshal(map[string]string{"user_id": userID})
	resp, err := client.Post(auth+"/dev/token", "application/json", bytes.NewReader(raw))
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out.AccessToken
}

func canCreate(roles []string) bool {
	for _, role := range roles {
		switch role {
		case "write", "edit", "clerk", "manager", "admin":
			return true
		}
	}
	return false
}

func countCreators(users []employee) int {
	n := 0
	for _, u := range users {
		if u.CanCreate {
			n++
		}
	}
	return n
}

func snapshot(lat []float64, mu *sync.Mutex) (float64, float64, float64) {
	mu.Lock()
	cp := append([]float64(nil), lat...)
	mu.Unlock()
	if len(cp) == 0 {
		return 0, 0, 0
	}
	sort.Float64s(cp)
	return pctile(cp, 0.50), pctile(cp, 0.95), pctile(cp, 0.99)
}

func pctile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	i := int(math.Ceil(p*float64(len(sorted)))) - 1
	if i < 0 {
		i = 0
	}
	if i >= len(sorted) {
		i = len(sorted) - 1
	}
	return sorted[i]
}

func pct(part, total int64) float64 {
	if total == 0 {
		return 0
	}
	return float64(part) * 100 / float64(total)
}
