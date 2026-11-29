//go:build e2e

// Package checks runs the common checks and the Parcel Desk checks P1 to P7
// against parcel-api. Run with `make check S=parcel-desk`.
//
// Environment:
//   - GWT_KEEP=1 keeps the stack up afterwards.
//   - GWT_REPEAT=n runs each of P1 to P6 n times (default 3); a check whose
//     runs disagree is reported as flaky.
//   - GWT_P7=0 skips the 6-minute load test.
package checks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Izmno/groundwork-tests/harness/common"
	"github.com/Izmno/groundwork-tests/harness/compose"
	"github.com/Izmno/groundwork-tests/harness/logs"
	"github.com/Izmno/groundwork-tests/harness/probe"
	"github.com/Izmno/groundwork-tests/harness/report"
	"github.com/Izmno/groundwork-tests/harness/toxi"
)

const (
	service  = "parcel-api"
	apiURL   = "http://localhost:18080"
	adminURL = "http://localhost:19090"
	toxiURL  = "http://localhost:18474"
	password = "pd-7Qx2-s3cret-41f"
	month    = "2026-10"
	seedRows = 2000000
)

var (
	scenarioDir, _ = filepath.Abs("..")
	repoRoot, _    = filepath.Abs("../../..")
	project        = compose.New(scenarioDir, "gwt-parcel-desk")
	rep            = report.New("parcel-desk")
	tc             = toxi.New(toxiURL)
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	rep.Groundwork = report.GroundworkFromGoMod(filepath.Join(scenarioDir, "go.mod"))
	if err := setup(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "setup:", err)
		_ = project.Down(ctx)
		os.Exit(1)
	}
	code := m.Run()
	if path, err := rep.Write(repoRoot, scenarioDir); err == nil {
		println("report written to", path)
	}
	if os.Getenv("GWT_KEEP") == "" {
		_ = project.Down(ctx)
	}
	os.Exit(code)
}

// setup starts the stack, waits for the migrations and loads the seed.
func setup(ctx context.Context) error {
	if err := freshAPI(ctx, nil); err != nil {
		return err
	}
	start := time.Now()
	out, err := project.Run(ctx, "exec", "-T", "postgres", "psql", "-U", "parcel", "-d", "parcels",
		"-v", "ON_ERROR_STOP=1", "-f", "/seed/seed.sql")
	if err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	if !strings.Contains(out, strconv.Itoa(seedRows)) {
		return fmt.Errorf("seed: unexpected output\n%s", out)
	}
	fmt.Printf("seed ready in %s\n", time.Since(start).Round(time.Millisecond))
	return nil
}

func target() common.Target {
	dsn := "postgres://parcel:" + password + "@127.0.0.1:1/parcels?sslmode=disable"
	return common.Target{
		Service: service,
		Prefix:  "PARCEL",
		Binary:  filepath.Join(scenarioDir, "bin", "parcel-api"),
		HostEnv: map[string]string{
			"PARCEL_DB_URL":           dsn,
			"PARCEL_DB_CONNECT_RETRY": "2s",
			"PARCEL_HTTP_ADDR":        "127.0.0.1:0",
			"PARCEL_ADMIN_ADDR":       "127.0.0.1:0",
		},
		RequiredVar:    "PARCEL_DB_URL",
		Malformed:      map[string]string{"PARCEL_STOP_TIMEOUT": "soon", "PARCEL_DB_MAX_CONNS": "many", "PARCEL_LOG_FORMAT": "yaml"},
		TypoVar:        "PARCEL_DB_MAX_CONN",
		AdminURL:       adminURL,
		LoadURL:        apiURL + "/parcels/PD-0000-0001",
		Secrets:        []string{password},
		ConfigMarkdown: filepath.Join(scenarioDir, "cmd", "parcel-api", "CONFIG.md"),
		ConfigDotEnv:   filepath.Join(scenarioDir, "cmd", "parcel-api", ".env.example"),
	}
}

func TestCommon(t *testing.T) {
	s := &common.Suite{Project: project, Report: rep, Targets: []common.Target{target()}}
	s.RunAll(t)
}

// ---- helpers ----

// freshAPI recreates parcel-api with debug faults on plus env, resets
// Toxiproxy and waits for readiness.
func freshAPI(ctx context.Context, env map[string]string) error {
	if err := setEnv(env); err != nil {
		return err
	}
	if err := project.Up(ctx, service); err != nil {
		return err
	}
	_ = tc.Reset(ctx)
	return probe.WaitFor(ctx, adminURL+"/readyz", http.StatusOK, 90*time.Second)
}

func setEnv(env map[string]string) error {
	all := map[string]string{"PARCEL_DEBUG_FAULTS": "true"}
	for k, v := range env {
		all[k] = v
	}
	return project.SetEnv(map[string]map[string]string{service: all})
}

func apiLogs(ctx context.Context) (string, []logs.Entry) {
	raw, _ := project.Logs(ctx, service)
	return raw, logs.Parse(raw)
}

// grep returns raw log lines containing any of subs, at most n.
func grep(raw string, n int, subs ...string) string {
	var out []string
	for _, l := range strings.Split(raw, "\n") {
		for _, s := range subs {
			if strings.Contains(l, s) {
				out = append(out, l)
				break
			}
		}
	}
	if len(out) > n {
		out = append(out[:n/2], append([]string{"..."}, out[len(out)-n/2:]...)...)
	}
	return strings.Join(out, "\n")
}

// createParcels registers n parcels with two scans each and returns their codes.
func createParcels(ctx context.Context, n int) ([]string, error) {
	codes := make([]string, n)
	errs := make(chan error, n)
	var wg sync.WaitGroup
	sem := make(chan struct{}, 16)
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			var out struct{ Code string }
			if err := postJSON(ctx, apiURL+"/parcels", newParcel(i), &out); err != nil {
				errs <- err
				return
			}
			for _, st := range []string{"received", "in_transit"} {
				if err := postJSON(ctx, apiURL+"/parcels/"+out.Code+"/scans", map[string]string{"depot": "Gent", "status": st}, nil); err != nil {
					errs <- err
					return
				}
			}
			codes[i] = out.Code
		}(i)
	}
	wg.Wait()
	close(errs)
	if err := <-errs; err != nil {
		return nil, err
	}
	return codes, nil
}

func newParcel(i int) map[string]any {
	return map[string]any{"sender": "Depot test", "recipient": fmt.Sprintf("Customer %d", i),
		"weight_g": 100 + i%29000, "postcode": fmt.Sprintf("%04d", 1000+i%9000)}
}

func postJSON(ctx context.Context, url string, body, out any) error {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		rb, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("POST %s: %d %s", url, resp.StatusCode, rb)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// vars is the admin /vars document.
type vars struct {
	Goroutines int    `json:"goroutines"`
	HeapAlloc  uint64 `json:"heap_alloc"`
	HeapInuse  uint64 `json:"heap_inuse"`
	Sys        uint64 `json:"sys"`
	State      string `json:"state"`
	Pool       struct {
		Total    int `json:"total"`
		Acquired int `json:"acquired"`
		Idle     int `json:"idle"`
	} `json:"pool"`
}

func getVars(ctx context.Context) (vars, error) {
	var v vars
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, adminURL+"/vars", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return v, err
	}
	defer resp.Body.Close()
	return v, json.NewDecoder(resp.Body).Decode(&v)
}

// sampler records /vars every interval until stopped.
type sampler struct {
	mu      sync.Mutex
	samples []struct {
		At time.Time
		V  vars
	}
	stop chan struct{}
	done chan struct{}
}

func startSampler(interval time.Duration) *sampler {
	s := &sampler{stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(s.done)
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			if v, err := getVars(context.Background()); err == nil {
				s.mu.Lock()
				s.samples = append(s.samples, struct {
					At time.Time
					V  vars
				}{time.Now(), v})
				s.mu.Unlock()
			}
			select {
			case <-s.stop:
				return
			case <-t.C:
			}
		}
	}()
	return s
}

func (s *sampler) Stop() { close(s.stop); <-s.done }

// maxIn returns the max goroutines and heap in [from, to).
func (s *sampler) maxIn(from, to time.Time) (gor int, heap uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.samples {
		if x.At.Before(from) || !x.At.Before(to) {
			continue
		}
		gor = max(gor, x.V.Goroutines)
		heap = max(heap, x.V.HeapAlloc)
	}
	return
}

// exportResult is what a CSV client saw.
type exportResult struct {
	Status   int
	Bytes    int64
	Rows     int64 // data rows (lines minus the header)
	Complete bool  // trailer X-Export-Complete: true
	Trailer  string
	Err      string
	ErrClass string // "" for a clean end of stream
	Started  time.Time
	Took     time.Duration
}

func (e exportResult) String() string {
	end := "clean EOF"
	if e.Err != "" {
		end = e.ErrClass + " (" + e.Err + ")"
	}
	return fmt.Sprintf("status %d, %d rows, %.1f MB, complete trailer=%v, end=%s, took %s",
		e.Status, e.Rows, float64(e.Bytes)/1e6, e.Complete, end, e.Took.Round(100*time.Millisecond))
}

// runExport downloads the October export reading at most bytesPerSec
// (0 = as fast as possible), like a finance laptop on a slow link.
func runExport(ctx context.Context, bytesPerSec int64) (res exportResult) {
	res.Started = time.Now()
	defer func() { res.Took = time.Since(res.Started) }()
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true, DisableCompression: true}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, apiURL+"/exports/delivered?month="+month, nil)
	resp, err := client.Do(req)
	if err != nil {
		res.Err, res.ErrClass = err.Error(), "request"
		return res
	}
	defer resp.Body.Close()
	res.Status = resp.StatusCode
	buf := make([]byte, 32<<10)
	var lines int64
	for {
		n, err := resp.Body.Read(buf)
		res.Bytes += int64(n)
		lines += int64(bytes.Count(buf[:n], []byte{'\n'}))
		if err == io.EOF {
			break
		}
		if err != nil {
			res.Err = err.Error()
			res.ErrClass = "truncated"
			if strings.Contains(err.Error(), "reset") {
				res.ErrClass = "reset"
			}
			break
		}
		if bytesPerSec > 0 {
			want := time.Duration(float64(res.Bytes) / float64(bytesPerSec) * float64(time.Second))
			if d := want - time.Since(res.Started); d > 0 {
				time.Sleep(d)
			}
		}
	}
	res.Rows = max(lines-1, 0)
	if res.Err == "" {
		res.Trailer = resp.Trailer.Get("X-Export-Rows")
		res.Complete = resp.Trailer.Get("X-Export-Complete") == "true"
	}
	return res
}

// repeats is GWT_REPEAT (default 3).
func repeats() int {
	if n, err := strconv.Atoi(os.Getenv("GWT_REPEAT")); err == nil && n > 0 {
		return n
	}
	return 3
}

// repeat runs fn n times and merges the results into one: the status is the
// common status, or Partial with "flaky" when runs disagree. Evidence comes
// from the first run with the worst status.
func repeat(t *testing.T, id, title string, fn func(t *testing.T, run int) report.Result) {
	t.Helper()
	n := repeats()
	var results []report.Result
	for i := 1; i <= n; i++ {
		r := fn(t, i)
		t.Logf("%s run %d/%d [%s]: %s", id, i, n, r.Status, r.Observed)
		results = append(results, r)
	}
	merged := results[0]
	merged.ID, merged.Title, merged.Target = id, title, service
	var obs []string
	statuses := map[report.Status]int{}
	var total time.Duration
	for i, r := range results {
		statuses[r.Status]++
		total += r.Duration
		obs = append(obs, fmt.Sprintf("run %d: %s, %s", i+1, r.Status, r.Observed))
	}
	merged.Duration = total
	merged.Observed = strings.Join(obs, " — ")
	if len(statuses) > 1 {
		merged.Status = report.Partial
		merged.Observed = "**flaky across runs** — " + merged.Observed
		for _, r := range results {
			if r.Status == report.Fail || r.Status == report.Error {
				merged.Evidence, merged.Verdict = r.Evidence, r.Verdict
				break
			}
		}
	}
	rep.Add(merged)
	t.Logf("%s %s [%s]", id, title, merged.Status)
}

func errResult(id string, err error) report.Result {
	return report.Result{ID: id, Status: report.Error, Observed: err.Error()}
}
