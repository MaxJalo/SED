package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type DirectoryUser struct {
	UserID           string   `json:"user_id"`
	FullName         string   `json:"full_name"`
	DepartmentCode   string   `json:"department_code"`
	OrganizationCode string   `json:"organization_code"`
	Roles            []string `json:"roles"`
}

type VirtualUser struct {
	ID            int
	IsAgent       bool
	User          DirectoryUser
	Token         string
	CanCreateMemo bool
	CanReadOrg    bool
}

type docPool struct {
	mu       sync.RWMutex
	byAuthor map[string][]string
	byOrg    map[string][]string
}

func newDocPool() *docPool {
	return &docPool{byAuthor: map[string][]string{}, byOrg: map[string][]string{}}
}

func (p *docPool) add(author, org, id string) {
	if id == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.byAuthor[author]) < 40 {
		p.byAuthor[author] = append(p.byAuthor[author], id)
	}
	if len(p.byOrg[org]) < 800 {
		p.byOrg[org] = append(p.byOrg[org], id)
	}
}

func (p *docPool) pickOwn(rng *rand.Rand, userID string) string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	ids := p.byAuthor[userID]
	if len(ids) == 0 {
		return ""
	}
	return ids[rng.Intn(len(ids))]
}

func (p *docPool) pickReadable(rng *rand.Rand, vu VirtualUser) string {
	own := p.pickOwn(rng, vu.User.UserID)
	if own != "" && (!vu.CanReadOrg || rng.Intn(2) == 0) {
		return own
	}
	if !vu.CanReadOrg {
		return own
	}
	p.mu.RLock()
	ids := p.byOrg[vu.User.OrganizationCode]
	var id string
	if len(ids) > 0 {
		id = ids[rng.Intn(len(ids))]
	}
	p.mu.RUnlock()
	if id != "" {
		return id
	}
	return own
}

func hasRole(roles []string, want string) bool {
	for _, role := range roles {
		if role == want {
			return true
		}
	}
	return false
}

func userCanCreateMemo(roles []string) bool {
	for _, role := range []string{"write", "edit", "clerk", "manager", "admin"} {
		if hasRole(roles, role) {
			return true
		}
	}
	return false
}

func userCanReadOrg(roles []string) bool {
	for _, role := range []string{"read", "edit", "clerk", "admin", "controller", "manager"} {
		if hasRole(roles, role) {
			return true
		}
	}
	return false
}

type StepMetrics struct {
	Concurrency int
	Duration    time.Duration
	Total       int64
	Errors      int64
	Status2xx   int64
	Status4xx   int64
	Status5xx   int64
	NetErrors   int64
	MCPOk       int64
	MCPErr      int64
	LatenciesMs []float64
}

type MCPWorker struct {
	mu     sync.Mutex
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout *bufio.Reader
	nextID int64
}

func startMCPPool(ctx context.Context, binPath, apiBase, token string, size int) ([]*MCPWorker, error) {
	pool := make([]*MCPWorker, 0, size)
	for i := 0; i < size; i++ {
		cmd := exec.CommandContext(ctx, binPath)
		cmd.Env = append(os.Environ(),
			"SED_BASE_URL="+apiBase,
			"SED_TOKEN="+token,
		)
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		stdoutPipe, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		w := &MCPWorker{
			cmd:    cmd,
			stdin:  stdin,
			stdout: bufio.NewReaderSize(stdoutPipe, 64*1024),
		}
		if err := w.init(); err != nil {
			return nil, fmt.Errorf("mcp worker %d init: %w", i, err)
		}
		pool = append(pool, w)
	}
	return pool, nil
}

func (w *MCPWorker) init() error {
	_, err := w.callRaw("initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "stress", "version": "1.0"},
	})
	if err != nil {
		return err
	}
	notif := `{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n"
	_, err = w.stdin.Write([]byte(notif))
	return err
}

func (w *MCPWorker) callRaw(method string, params any) (json.RawMessage, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.nextID++
	id := w.nextID
	reqBytes, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	})
	reqBytes = append(reqBytes, '\n')
	if _, err := w.stdin.Write(reqBytes); err != nil {
		return nil, err
	}
	line, err := w.stdout.ReadBytes('\n')
	if err != nil {
		return nil, err
	}
	var resp struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(line, &resp); err != nil {
		return nil, err
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("mcp error: %s", resp.Error.Message)
	}
	return resp.Result, nil
}

func (w *MCPWorker) CallTool(name string, args map[string]any) error {
	res, err := w.callRaw("tools/call", map[string]any{
		"name":      name,
		"arguments": args,
	})
	if err != nil {
		return err
	}
	var out struct {
		IsError bool `json:"isError"`
	}
	_ = json.Unmarshal(res, &out)
	if out.IsError {
		return fmt.Errorf("tool %s returned isError", name)
	}
	return nil
}

func issueDevToken(client *http.Client, authURL, userID string) (string, error) {
	b, _ := json.Marshal(map[string]string{"user_id": userID})
	req, _ := http.NewRequest(http.MethodPost, authURL+"/dev/token", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		io.Copy(io.Discard, resp.Body)
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.AccessToken, nil
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * p)
	return sorted[idx]
}

func pctUnder1s(sorted []float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	n := sort.Search(len(sorted), func(i int) bool { return sorted[i] >= 1000.0 })
	return float64(n) * 100.0 / float64(len(sorted))
}

func formatHist(sorted []float64) string {
	if len(sorted) == 0 {
		return "empty"
	}
	bounds := []float64{10, 25, 50, 100, 250, 500, 1000, 2000, 5000}
	counts := make([]int, len(bounds)+1)
	for _, v := range sorted {
		placed := false
		for i, b := range bounds {
			if v <= b {
				counts[i]++
				placed = true
				break
			}
		}
		if !placed {
			counts[len(bounds)]++
		}
	}
	labels := []string{"<=10", "<=25", "<=50", "<=100", "<=250", "<=500", "<=1s", "<=2s", "<=5s", ">5s"}
	parts := make([]string, 0, len(labels))
	total := float64(len(sorted))
	for i, lbl := range labels {
		parts = append(parts, fmt.Sprintf("%s:%d(%.1f%%)", lbl, counts[i], float64(counts[i])*100.0/total))
	}
	return strings.Join(parts, " ")
}

func main() {
	baseURL := flag.String("base", "http://127.0.0.1:8000", "API base URL")
	authURL := flag.String("auth", "http://127.0.0.1:8091", "temp-auth base URL")
	totalUsers := flag.Int("users", 10000, "virtual user pool size")
	agentPct := flag.Int("agents", 60, "percentage of agents")
	stepDur := flag.Duration("step-dur", 15*time.Second, "duration per ramp step")
	mcpSize := flag.Int("mcp-pool", 60, "number of persistent sed-mcp stdio workers")
	stepsFlag := flag.String("steps", "500,1500,3000,6000,10000", "comma-separated concurrency steps")
	flag.Parse()

	client := &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
			MaxIdleConns:        4000,
			MaxIdleConnsPerHost: 4000,
			IdleConnTimeout:     60 * time.Second,
		},
	}

	// 1. Fetch directory users from temp-auth
	resp, err := client.Get(*authURL + "/dev/directory")
	if err != nil {
		fmt.Fprintf(os.Stderr, "fetch directory: %v\n", err)
		os.Exit(1)
	}
	var dirBody struct {
		Items []DirectoryUser `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&dirBody); err != nil {
		resp.Body.Close()
		fmt.Fprintf(os.Stderr, "decode directory: %v\n", err)
		os.Exit(1)
	}
	resp.Body.Close()
	if len(dirBody.Items) == 0 {
		fmt.Fprintln(os.Stderr, "no users in directory")
		os.Exit(1)
	}
	fmt.Printf("Loaded %d directory employees from temp-auth\n", len(dirBody.Items))

	// 2. Issue 10,000 real session tokens from temp-auth (60% agents, 40% humans)
	var validUsers []DirectoryUser
	for _, u := range dirBody.Items {
		if tok, err := issueDevToken(client, *authURL, u.UserID); err == nil && tok != "" {
			validUsers = append(validUsers, u)
		}
	}
	if len(validUsers) == 0 {
		fmt.Fprintln(os.Stderr, "no passwordless users available in temp-auth")
		os.Exit(1)
	}
	fmt.Printf("Verified %d passwordless directory employees; issuing %d tokens from temp-auth...\n", len(validUsers), *totalUsers)

	vus := make([]VirtualUser, *totalUsers)
	var tokenWG sync.WaitGroup
	sem := make(chan struct{}, 64)
	var tokErrs atomic.Int64
	for i := 0; i < *totalUsers; i++ {
		tokenWG.Add(1)
		go func(idx int) {
			defer tokenWG.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			u := validUsers[idx%len(validUsers)]
			tok, err := issueDevToken(client, *authURL, u.UserID)
			if err != nil || tok == "" {
				tokErrs.Add(1)
				return
			}
			isAgent := (idx * 100 / *totalUsers) < *agentPct
			vus[idx] = VirtualUser{
				ID: idx, IsAgent: isAgent, User: u, Token: tok,
				CanCreateMemo: userCanCreateMemo(u.Roles),
				CanReadOrg:    userCanReadOrg(u.Roles),
			}
		}(i)
	}
	tokenWG.Wait()
	var readyVUs []VirtualUser
	var authorVUs []VirtualUser
	for _, vu := range vus {
		if vu.Token == "" {
			continue
		}
		readyVUs = append(readyVUs, vu)
		if vu.CanCreateMemo {
			authorVUs = append(authorVUs, vu)
		}
	}
	vus = readyVUs
	if len(authorVUs) == 0 {
		authorVUs = vus
	}
	fmt.Printf("Issued %d valid tokens (errors=%d, %d%% agents, %d%% humans)\n", len(vus), tokErrs.Load(), *agentPct, 100-*agentPct)

	// 3. Build sed-mcp binary and start persistent MCP worker pool
	tmpBin := filepath.Join(os.TempDir(), "sed-mcp-stress.exe")
	buildCmd := exec.Command("go", "build", "-o", tmpBin, ".")
	buildCmd.Dir = filepath.Join("..", "..", "services", "mcp")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build sed-mcp: %v\n%s\n", err, string(out))
		os.Exit(1)
	}
	defer os.Remove(tmpBin)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mcpPool, err := startMCPPool(ctx, tmpBin, *baseURL, authorVUs[0].Token, *mcpSize)
	if err != nil {
		fmt.Fprintf(os.Stderr, "start mcp pool: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Started %d persistent sed-mcp stdio workers\n", len(mcpPool))

	// 4. Seed baseline [STRESS] documents only as employees who may create a memo.
	docs := newDocPool()
	seeded := 0
	for i := 0; i < 40 && len(authorVUs) > 0; i++ {
		vu := authorVUs[i%len(authorVUs)]
		id, code, rawErr := createDocDebug(client, *baseURL, vu.Token, fmt.Sprintf("[STRESS] Базовый документ %d", i), vu.User.DepartmentCode, vu.User.UserID)
		if code >= 200 && code < 300 && id != "" {
			docs.add(vu.User.UserID, vu.User.OrganizationCode, id)
			seeded++
		} else if i == 0 {
			fmt.Printf("Seed probe #0 failed: code=%d body=%s\n", code, rawErr)
		}
	}
	fmt.Printf("Seeded %d baseline [STRESS] documents\n\n", seeded)

	// 5. Stepped ramp-up
	stepParts := strings.Split(*stepsFlag, ",")
	for _, sp := range stepParts {
		var conc int
		fmt.Sscanf(strings.TrimSpace(sp), "%d", &conc)
		if conc <= 0 {
			continue
		}
		m := runStep(client, *baseURL, vus, mcpPool, conc, *stepDur, docs)
		sort.Float64s(m.LatenciesMs)
		errPct := 0.0
		if m.Total > 0 {
			errPct = float64(m.Errors) * 100.0 / float64(m.Total)
		}
		p50 := percentile(m.LatenciesMs, 0.50)
		p95 := percentile(m.LatenciesMs, 0.95)
		p99 := percentile(m.LatenciesMs, 0.99)
		maxMs := percentile(m.LatenciesMs, 1.0)
		rps := float64(m.Total) / m.Duration.Seconds()

		fmt.Printf("STEP users=%5d | req=%6d | rps=%7.1f | err=%5.2f%% (4xx=%d 5xx=%d net=%d mcpErr=%d) | 2xx=%d | p50=%6.1fms p95=%6.1fms p99=%6.1fms max=%6.1fms | <1s=%5.1f%%\n",
			conc, m.Total, rps, errPct, m.Status4xx, m.Status5xx, m.NetErrors, m.MCPErr, m.Status2xx, p50, p95, p99, maxMs, pctUnder1s(m.LatenciesMs))
		fmt.Printf("  HIST %s\n", formatHist(m.LatenciesMs))

		if errPct > 10.0 {
			fmt.Printf("DEGRADATION REACHED at conc=%d (err=%.2f%%) — stopping ramp.\n", conc, errPct)
			break
		}
	}
}

func runStep(client *http.Client, baseURL string, vus []VirtualUser, mcpPool []*MCPWorker, conc int, dur time.Duration, docs *docPool) StepMetrics {
	var total, errs, s2xx, s4xx, s5xx, netErrs, mcpOk, mcpErr atomic.Int64
	var latMu sync.Mutex
	latencies := make([]float64, 0, conc*10)

	stopAt := time.Now().Add(dur)
	var wg sync.WaitGroup
	wg.Add(conc)
	start := time.Now()

	for w := 0; w < conc; w++ {
		go func(workerIdx int) {
			defer wg.Done()
			rng := rand.New(rand.NewSource(time.Now().UnixNano() + int64(workerIdx)))
			for time.Now().Before(stopAt) {
				vu := vus[rng.Intn(len(vus))]
				t0 := time.Now()
				code, isMCP, err := actWithinRights(client, baseURL, vu, rng, docs, mcpPool)

				ms := float64(time.Since(t0).Microseconds()) / 1000.0
				total.Add(1)
				if isMCP {
					if err != nil {
						errs.Add(1)
						mcpErr.Add(1)
					} else {
						mcpOk.Add(1)
						s2xx.Add(1)
					}
				} else if err != nil {
					errs.Add(1)
					netErrs.Add(1)
				} else if code >= 500 {
					errs.Add(1)
					s5xx.Add(1)
				} else if code >= 400 {
					errs.Add(1)
					s4xx.Add(1)
				} else {
					s2xx.Add(1)
				}

				latMu.Lock()
				latencies = append(latencies, ms)
				latMu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	return StepMetrics{
		Concurrency: conc,
		Duration:    time.Since(start),
		Total:       total.Load(),
		Errors:      errs.Load(),
		Status2xx:   s2xx.Load(),
		Status4xx:   s4xx.Load(),
		Status5xx:   s5xx.Load(),
		NetErrors:   netErrs.Load(),
		MCPOk:       mcpOk.Load(),
		MCPErr:      mcpErr.Load(),
		LatenciesMs: latencies,
	}
}

func actWithinRights(client *http.Client, baseURL string, vu VirtualUser, rng *rand.Rand, docs *docPool, mcpPool []*MCPWorker) (int, bool, error) {
	roll := rng.Intn(100)
	switch {
	case roll < 22:
		code, err := doGet(client, baseURL+"/v1/documents?limit=20", vu.Token)
		return code, false, err
	case roll < 36:
		code, err := doGet(client, baseURL+"/v1/tasks/summary", vu.Token)
		return code, false, err
	case roll < 48:
		code, err := doGet(client, baseURL+"/v1/tasks?limit=20&tab=to_me", vu.Token)
		return code, false, err
	case roll < 56:
		code, err := doGet(client, baseURL+"/v1/profile", vu.Token)
		return code, false, err
	case roll < 64:
		code, err := doGet(client, baseURL+"/v1/calendar", vu.Token)
		return code, false, err
	case roll < 74 && vu.CanCreateMemo:
		id, code, err := createDoc(client, baseURL, vu.Token, fmt.Sprintf("[STRESS] Документ %d", vu.ID), vu.User.DepartmentCode, vu.User.UserID)
		if err == nil && code >= 200 && code < 300 && id != "" {
			docs.add(vu.User.UserID, vu.User.OrganizationCode, id)
		}
		return code, false, err
	case roll < 84:
		if id := docs.pickReadable(rng, vu); id != "" {
			code, err := doGet(client, baseURL+"/v1/documents/"+id, vu.Token)
			return code, false, err
		}
		code, err := doGet(client, baseURL+"/v1/tasks/summary", vu.Token)
		return code, false, err
	case roll < 92:
		if id := docs.pickOwn(rng, vu.User.UserID); id != "" {
			code, err := doJSON(client, "POST", baseURL+"/v1/documents/"+id+"/comments", vu.Token, map[string]any{"body": "[STRESS] комментарий"})
			return code, false, err
		}
		code, err := doGet(client, baseURL+"/v1/directory", vu.Token)
		return code, false, err
	case roll < 97 && vu.CanCreateMemo:
		if id := docs.pickOwn(rng, vu.User.UserID); id != "" {
			code, err := uploadOwnFile(client, baseURL, id, vu.Token)
			return code, false, err
		}
		code, err := doGet(client, baseURL+"/v1/bookmarks", vu.Token)
		return code, false, err
	default:
		if vu.IsAgent && len(mcpPool) > 0 {
			mw := mcpPool[rng.Intn(len(mcpPool))]
			if rng.Intn(2) == 0 {
				return 0, true, mw.CallTool("whoami", map[string]any{})
			}
			return 0, true, mw.CallTool("find", map[string]any{"query": "STRESS", "limit": 5})
		}
		now := time.Now().Add(time.Duration(2+rng.Intn(48)) * time.Hour).Truncate(time.Hour)
		code, err := doJSON(client, "POST", baseURL+"/v1/calendar/events", vu.Token, map[string]any{
			"scope": "personal", "kind": "event", "title": fmt.Sprintf("[STRESS] Событие %d", vu.ID),
			"starts_at": now.Format(time.RFC3339), "ends_at": now.Add(time.Hour).Format(time.RFC3339),
			"repeat_rule": "none",
		})
		return code, false, err
	}
}

func doGet(client *http.Client, url, token string) (int, error) {
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return resp.StatusCode, nil
}

func doJSON(client *http.Client, method, url, token string, body any) (int, error) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, url, bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", fmt.Sprintf("stress-%d-%d", time.Now().UnixNano(), rand.Int63()))
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return resp.StatusCode, nil
}

func createDocDebug(client *http.Client, baseURL, token, title, dept, addressee string) (string, int, string) {
	b, _ := json.Marshal(map[string]any{
		"type_code":                 "служебная_записка",
		"title":                     title,
		"body":                      "[STRESS] test payload",
		"addressee_department_code": dept,
		"addressee_user_id":         addressee,
		"importance":                "обычная",
	})
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/v1/documents", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", fmt.Sprintf("stress-%d-%d", time.Now().UnixNano(), rand.Int63()))
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, err.Error()
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out struct {
		ID       string `json:"id"`
		Document *struct {
			ID string `json:"id"`
		} `json:"document"`
	}
	_ = json.Unmarshal(raw, &out)
	id := out.ID
	if id == "" && out.Document != nil {
		id = out.Document.ID
	}
	return id, resp.StatusCode, string(raw)
}

func createDoc(client *http.Client, baseURL, token, title, dept, addressee string) (string, int, error) {
	b, _ := json.Marshal(map[string]any{
		"type_code":                 "служебная_записка",
		"title":                     title,
		"body":                      "[STRESS] test payload",
		"addressee_department_code": dept,
		"addressee_user_id":         addressee,
		"importance":                "обычная",
	})
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/v1/documents", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", fmt.Sprintf("stress-%d-%d", time.Now().UnixNano(), rand.Int63()))
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out struct {
		ID       string `json:"id"`
		Document *struct {
			ID string `json:"id"`
		} `json:"document"`
	}
	_ = json.Unmarshal(raw, &out)
	id := out.ID
	if id == "" && out.Document != nil {
		id = out.Document.ID
	}
	return id, resp.StatusCode, nil
}

func uploadOwnFile(client *http.Client, baseURL, docID, token string) (int, error) {
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/v1/files", strings.NewReader("[STRESS] file payload"))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("X-Document-Id", docID)
	req.Header.Set("X-File-Name", "stress.txt")
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	return resp.StatusCode, nil
}
