//go:build e2e

// Package checks runs the common checks and the Price Board checks B1 to B7
// (plus B0, B8 and the page's suspects) against the price-board stack.
// Run with `make check S=price-board`.
package checks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Izmno/groundwork-tests/harness/common"
	"github.com/Izmno/groundwork-tests/harness/compose"
	"github.com/Izmno/groundwork-tests/harness/load"
	"github.com/Izmno/groundwork-tests/harness/logs"
	"github.com/Izmno/groundwork-tests/harness/probe"
	"github.com/Izmno/groundwork-tests/harness/report"
	"github.com/Izmno/groundwork-tests/harness/toxi"
)

const (
	keyV1      = "partner-key-v1-7c41e9b2"
	keyV2      = "partner-key-v2-d18f0a6c"
	pgPassword = "pg-secret-3f9a1d"
	partnerURL = "http://localhost:18090"
)

var (
	scenarioDir, _ = filepath.Abs("..")
	repoRoot, _    = filepath.Abs("../../..")
	secretsDir     = filepath.Join(scenarioDir, "secrets")
	project        = compose.New(scenarioDir, "gwt-price-board")
	rep            = report.New("price-board")
	tc             = toxi.New("http://localhost:18474")
)

type replica struct {
	Service  string
	APIURL   string
	AdminURL string
}

var replicas = []replica{
	{"price-board-1", "http://localhost:18081", "http://localhost:19091"},
	{"price-board-2", "http://localhost:18082", "http://localhost:19092"},
	{"price-board-3", "http://localhost:18083", "http://localhost:19093"},
}

func TestMain(m *testing.M) {
	ctx := context.Background()
	rep.Groundwork = report.GroundworkFromGoMod(filepath.Join(scenarioDir, "go.mod"))
	code := m.Run()
	if path, err := rep.Write(repoRoot, scenarioDir); err == nil {
		println("report written to", path)
	}
	restoreSecrets()
	if os.Getenv("GWT_KEEP") == "" {
		_ = project.Down(ctx)
	}
	os.Exit(code)
}

func target() common.Target {
	return common.Target{
		Service: "price-board-1",
		Prefix:  "PRICE",
		Binary:  filepath.Join(scenarioDir, "bin", "price-board"),
		HostEnv: map[string]string{
			"PRICE_REDIS_ADDR":   "127.0.0.1:1",
			"PRICE_POSTGRES_DSN": "postgres://price:" + pgPassword + "@127.0.0.1:1/price",
			"PRICE_PARTNER_URL":  "http://127.0.0.1:1",
			"PRICE_PARTNER_KEY":  keyV1,
			"PRICE_HTTP_ADDR":    "127.0.0.1:0",
			"PRICE_ADMIN_ADDR":   "127.0.0.1:0",
		},
		RequiredVar:    "PRICE_REDIS_ADDR",
		Malformed:      map[string]string{"PRICE_REFRESH_INTERVAL": "often", "PRICE_LRU_SIZE": "lots", "PRICE_SNAPSHOT_AT": "2am"},
		TypoVar:        "PRICE_REFRESH_INTERVALL",
		AdminURL:       "http://localhost:19091",
		LoadURL:        "http://localhost:18081/stations/42/prices",
		Secrets:        []string{keyV1, pgPassword},
		ConfigMarkdown: filepath.Join(scenarioDir, "cmd", "price-board", "CONFIG.md"),
		ConfigDotEnv:   filepath.Join(scenarioDir, "cmd", "price-board", ".env.example"),
	}
}

// TestCommon runs C1 to C13 against one replica. The three replicas run
// the same binary and config, so one target is representative.
func TestCommon(t *testing.T) {
	s := &common.Suite{Project: project, Report: rep, Targets: []common.Target{target()}}
	s.RunAll(t)
}

// ---------------------------------------------------------------- helpers

// stack recreates every replica with env (applied to all three) and waits
// until all are ready and the first refresh has written data.
func stack(t *testing.T, env map[string]string, waitData bool) {
	t.Helper()
	ctx := context.Background()
	restoreSecrets()
	_ = tc.Reset(ctx)
	if err := project.Up(ctx); err != nil {
		t.Fatal(err)
	}
	setPartner(t, map[string]any{"latency_min": "50ms", "latency_max": "200ms", "error_rate": 0, "slow_rate": 0, "slow_latency": "10s"})
	overrides := map[string]map[string]string{}
	var names []string
	for _, r := range replicas {
		overrides[r.Service] = env
		names = append(names, r.Service)
	}
	if err := project.SetEnv(overrides); err != nil {
		t.Fatal(err)
	}
	if err := project.Up(ctx, names...); err != nil {
		t.Fatal(err)
	}
	for _, r := range replicas {
		if err := probe.WaitFor(ctx, r.AdminURL+"/readyz", 200, 90*time.Second); err != nil {
			t.Fatalf("%s not ready: %v", r.Service, err)
		}
	}
	if waitData {
		waitFresh(t, 60*time.Second)
	}
}

// waitFresh waits until the last complete refresh is younger than 30s.
func waitFresh(t *testing.T, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if age := dataAge(replicas[0]); age >= 0 && age < 30 {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("no fresh data after %s", timeout)
}

func setPartner(t *testing.T, ctl map[string]any) {
	t.Helper()
	b, _ := json.Marshal(ctl)
	var lastErr error
	for range 40 {
		resp, err := http.Post(partnerURL+"/control", "application/json", bytes.NewReader(b))
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != 200 {
				t.Fatalf("partner control: %d %s", resp.StatusCode, body)
			}
			return
		}
		lastErr = err
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatalf("partner control: %v", lastErr)
}

type partnerStats struct {
	Requests, OK, Unauthorized, Errors, Slow int64
	ByReplica                                map[string]int64 `json:"by_replica"`
}

func getPartnerStats() partnerStats {
	var out struct{ Stats partnerStats }
	resp, err := http.Get(partnerURL + "/control")
	if err != nil {
		return partnerStats{}
	}
	defer resp.Body.Close()
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out.Stats
}

func resetPartnerStats() {
	resp, err := http.Post(partnerURL+"/control/reset-stats", "", nil)
	if err == nil {
		resp.Body.Close()
	}
}

type jobs struct {
	Replica         string  `json:"replica"`
	RefreshRunning  bool    `json:"refresh_running"`
	RefreshPage     int     `json:"refresh_page"`
	RefreshLock     string  `json:"refresh_lock"`
	DataAgeSeconds  float64 `json:"data_age_seconds"`
	SnapshotRunning bool    `json:"snapshot_running"`
}

func getJobs(r replica) (jobs, error) {
	var j jobs
	c := http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(r.AdminURL + "/admin/jobs")
	if err != nil {
		return j, err
	}
	defer resp.Body.Close()
	return j, json.NewDecoder(resp.Body).Decode(&j)
}

// metric scrapes one sample from /metrics, -1 when absent.
func metric(r replica, name string) float64 {
	c := http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(r.AdminURL + "/metrics")
	if err != nil {
		return -1
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, name+" ") {
			v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimPrefix(line, name)), 64)
			if err == nil {
				return v
			}
		}
	}
	return -1
}

func dataAge(r replica) float64 { return metric(r, "price_data_age_seconds") }

func post(url string) int {
	c := http.Client{Timeout: 3 * time.Minute}
	resp, err := c.Post(url, "text/plain", nil)
	if err != nil {
		return 0
	}
	resp.Body.Close()
	return resp.StatusCode
}

func redisCLI(args ...string) string {
	out, _ := project.Run(context.Background(), append([]string{"exec", "-T", "redis", "redis-cli"}, args...)...)
	return strings.TrimSpace(out)
}

func serviceLogs(svc string) (string, []logs.Entry) {
	raw, _ := project.Logs(context.Background(), svc)
	return raw, logs.Parse(raw)
}

func since(es []logs.Entry, t time.Time) []logs.Entry {
	var out []logs.Entry
	for _, e := range es {
		if !e.Time.Before(t) {
			out = append(out, e)
		}
	}
	return out
}

func grep(raw string, needles ...string) string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		for _, n := range needles {
			if strings.Contains(line, n) {
				out = append(out, line)
				break
			}
		}
	}
	return strings.Join(out, "\n")
}

func head(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = append(lines[:n], fmt.Sprintf("... (%d more lines)", len(lines)-n))
	}
	return strings.Join(lines, "\n")
}

// writeSecret replaces a file in the secrets directory atomically (rename),
// which is how Kubernetes updates mounted secrets.
func writeSecret(t *testing.T, name, value string) {
	t.Helper()
	tmp := filepath.Join(secretsDir, "."+name+".tmp")
	if err := os.WriteFile(tmp, []byte(value+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, filepath.Join(secretsDir, name)); err != nil {
		t.Fatal(err)
	}
}

func restoreSecrets() {
	for name, v := range map[string]string{"partner_key": keyV1, "partner_accepted_keys": keyV1} {
		_ = os.WriteFile(filepath.Join(secretsDir, name), []byte(v+"\n"), 0o644)
	}
}

// readTraffic is the mobile-app read mix: 80% station prices, 20% nearby
// search over a fixed set of 200 points (so the fallback cache can hold them).
func readTraffic(urls func() string) load.RequestFunc {
	return func(ctx context.Context, i int) (*http.Request, error) {
		base := urls()
		var u string
		if i%5 == 4 {
			p := nearPoints[i%len(nearPoints)]
			u = fmt.Sprintf("%s/stations?near=%.4f,%.4f&radius=5km", base, p[0], p[1])
		} else {
			u = fmt.Sprintf("%s/stations/%d/prices", base, 1+rand.IntN(3000))
		}
		return http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	}
}

var nearPoints = func() [][2]float64 {
	r := rand.New(rand.NewPCG(1, 2))
	out := make([][2]float64, 200)
	for i := range out {
		out[i] = [2]float64{49.6 + r.Float64()*1.8, 2.8 + r.Float64()*3.3}
	}
	return out
}()

func roundRobin(rs []replica) func() string {
	var n atomic.Int64
	return func() string { return rs[int(n.Add(1))%len(rs)].APIURL }
}

// warm reads every station and near point once through each replica so
// their fallback caches hold the full data set.
func warm(t *testing.T) {
	t.Helper()
	c := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 32}}
	for _, r := range replicas {
		var wg sync.WaitGroup
		sem := make(chan struct{}, 32)
		get := func(u string) {
			defer wg.Done()
			defer func() { <-sem }()
			if resp, err := c.Get(u); err == nil {
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
			}
		}
		for id := 1; id <= 3000; id++ {
			wg.Add(1)
			sem <- struct{}{}
			go get(fmt.Sprintf("%s/stations/%d/prices", r.APIURL, id))
		}
		for _, p := range nearPoints {
			wg.Add(1)
			sem <- struct{}{}
			go get(fmt.Sprintf("%s/stations?near=%.4f,%.4f&radius=5km", r.APIURL, p[0], p[1]))
		}
		wg.Wait()
	}
}

func failures(res *load.Result) int {
	n := 0
	for _, s := range res.Samples {
		if s.Status != 200 {
			n++
		}
	}
	return n
}

func record(t *testing.T, res report.Result) {
	t.Helper()
	rep.Add(res)
	t.Logf("%s %s [%s]: %s", res.ID, res.Title, res.Status, res.Observed)
}

func pass(ok bool) report.Status {
	if ok {
		return report.Pass
	}
	return report.Fail
}
