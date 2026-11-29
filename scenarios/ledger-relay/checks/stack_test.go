//go:build e2e

package checks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Izmno/groundwork-tests/harness/load"
	"github.com/Izmno/groundwork-tests/harness/logs"
	"github.com/Izmno/groundwork-tests/harness/probe"
	"github.com/Izmno/groundwork-tests/harness/toxi"
)

var mainServices = []string{"ledger-api", "relay-1", "relay-2", "totals-consumer"}

var admins = map[string]string{
	"ledger-api": apiAdmin, "relay-1": relay1Admin, "relay-2": relay2Admin,
	"totals-consumer": totalsAdmin, "ledger-combined": combAdmin,
}

var prefixes = map[string]string{
	"ledger-api": "LEDGER", "relay-1": "RELAY", "relay-2": "RELAY",
	"totals-consumer": "TOTALS", "ledger-combined": "LEDGER",
}

// reset brings the main stack up with fault injection enabled and the
// given extra env per service, recreating the main services, and waits
// until all of them are ready. Toxiproxy is reset and nats unpaused.
func reset(ctx context.Context, extra map[string]map[string]string) error {
	_ = project.Unpause(ctx, "nats")
	_ = toxi.New(toxiURL).Reset(ctx)
	_, _ = project.Run(ctx, "rm", "-sf", "ledger-combined")
	env := map[string]map[string]string{}
	for _, s := range mainServices {
		env[s] = map[string]string{prefixes[s] + "_DEBUG_FAULTS": "true"}
		for k, v := range extra[s] {
			env[s][k] = v
		}
	}
	if err := project.SetEnv(env); err != nil {
		return err
	}
	if err := project.Up(ctx, mainServices...); err != nil {
		return err
	}
	for _, s := range mainServices {
		if err := probe.WaitFor(ctx, admins[s]+"/readyz", http.StatusOK, 90*time.Second); err != nil {
			return fmt.Errorf("%s not ready: %w", s, err)
		}
	}
	return nil
}

// ---- load ----

var keySeq atomic.Int64

// chargeLoad posts charges with unique idempotency keys to base at rate/s.
func chargeLoad(ctx context.Context, base string, rate int, d time.Duration) *load.Result {
	run := time.Now().UnixNano()
	return load.Run(ctx, load.Config{
		Rate: rate, Duration: d, Timeout: 10 * time.Second,
		Request: func(ctx context.Context, i int) (*http.Request, error) {
			card := fmt.Sprintf("card-%04d", rand.IntN(1000))
			body := fmt.Sprintf(`{"amount":%d,"merchant_id":"m-%02d"}`, 1+rand.IntN(5000), rand.IntN(20))
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/cards/"+card+"/charges", strings.NewReader(body))
			if err != nil {
				return nil, err
			}
			req.Header.Set("Idempotency-Key", fmt.Sprintf("load-%d-%d-%d", run, i, keySeq.Add(1)))
			req.Header.Set("Content-Type", "application/json")
			return req, nil
		},
	})
}

// background starts chargeLoad and returns a function that waits for it.
func background(base string, rate int, d time.Duration) (wait func() *load.Result, cancel func()) {
	ctx, c := context.WithCancel(context.Background())
	ch := make(chan *load.Result, 1)
	go func() { ch <- chargeLoad(ctx, base, rate, d) }()
	var res *load.Result
	return func() *load.Result {
		if res == nil {
			res = <-ch
		}
		return res
	}, c
}

func non2xx(r *load.Result) int {
	n := 0
	for _, s := range r.Samples {
		if s.Status < 200 || s.Status >= 300 {
			n++
		}
	}
	return n
}

// ---- database ----

// Snapshot is the consistency state across both databases.
type Snapshot struct {
	Outbox, Unsent, Processed, Duplicates, Violations int64
	LedgerNet, TotalsNet                                int64
	Charges                                             int64
}

func (s Snapshot) String() string {
	return fmt.Sprintf("outbox %d (unsent %d), processed %d (duplicate deliveries %d), order violations %d, ledger net %d, totals net %d",
		s.Outbox, s.Unsent, s.Processed, s.Duplicates, s.Violations, s.LedgerNet, s.TotalsNet)
}

// Holds reports whether the invariant holds.
func (s Snapshot) Holds() bool {
	return s.Unsent == 0 && s.Processed == s.Outbox && s.LedgerNet == s.TotalsNet
}

func snapshot(ctx context.Context) (Snapshot, error) {
	var s Snapshot
	l, err := pgx.Connect(ctx, fmt.Sprintf(adminDSN, "ledger"))
	if err != nil {
		return s, err
	}
	defer l.Close(ctx)
	tdb, err := pgx.Connect(ctx, fmt.Sprintf(adminDSN, "totals"))
	if err != nil {
		return s, err
	}
	defer tdb.Close(ctx)
	if err := l.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE sent_at IS NULL) FROM outbox`).Scan(&s.Outbox, &s.Unsent); err != nil {
		return s, err
	}
	if err := l.QueryRow(ctx, `SELECT coalesce(sum(initial_balance - balance), 0) FROM cards`).Scan(&s.LedgerNet); err != nil {
		return s, err
	}
	if err := l.QueryRow(ctx, `SELECT count(*) FROM operations WHERE kind = 'charge'`).Scan(&s.Charges); err != nil {
		return s, err
	}
	if err := tdb.QueryRow(ctx, `SELECT count(*), coalesce(sum(deliveries - 1), 0) FROM processed_events`).Scan(&s.Processed, &s.Duplicates); err != nil {
		return s, err
	}
	if err := tdb.QueryRow(ctx, `SELECT count(*) FROM order_violations`).Scan(&s.Violations); err != nil {
		return s, err
	}
	if err := tdb.QueryRow(ctx, `SELECT coalesce(sum(charged - refunded), 0) FROM merchant_daily_totals`).Scan(&s.TotalsNet); err != nil {
		return s, err
	}
	return s, nil
}

// settle waits until the outbox is drained and every event is applied, or
// timeout. It returns the last snapshot and how long it took.
func settle(ctx context.Context, timeout time.Duration) (Snapshot, time.Duration, error) {
	start := time.Now()
	for {
		s, err := snapshot(ctx)
		if err == nil && s.Holds() {
			return s, time.Since(start), nil
		}
		if time.Since(start) > timeout {
			if err == nil {
				err = fmt.Errorf("not settled after %s", timeout)
			}
			return s, time.Since(start), err
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func unsent(ctx context.Context) int64 {
	s, _ := snapshot(ctx)
	return s.Unsent
}

// ---- service helpers ----

func stats(admin string) map[string]any {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(admin + "/stats")
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return m
}

func num(m map[string]any, k string) int64 {
	if f, ok := m[k].(float64); ok {
		return int64(f)
	}
	return 0
}

func post(url string) (int, error) {
	resp, err := http.Post(url, "text/plain", nil)
	if err != nil {
		return 0, err
	}
	resp.Body.Close()
	return resp.StatusCode, nil
}

func serviceLogs(ctx context.Context, svc string) (string, []logs.Entry) {
	raw, _ := project.Logs(ctx, svc)
	return raw, logs.Parse(raw)
}

// before reports whether a appears before b in the list (both present).
func before(list []string, a, b string) bool {
	i, j := slices.Index(list, a), slices.Index(list, b)
	return i >= 0 && j >= 0 && i < j
}

func count(es []logs.Entry, msg string) int { return len(logs.Find(es, msg)) }

func grepLines(raw string, subs ...string) string {
	var out []string
	for _, l := range strings.Split(raw, "\n") {
		for _, s := range subs {
			if strings.Contains(l, s) {
				out = append(out, l)
				break
			}
		}
	}
	return strings.Join(out, "\n")
}

func postJSON(url, key, body string) (int, []byte, http.Header, error) {
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer resp.Body.Close()
	var b bytes.Buffer
	_, _ = b.ReadFrom(resp.Body)
	return resp.StatusCode, b.Bytes(), resp.Header, nil
}

func jsonDecode(r interface{ Read([]byte) (int, error) }, v any) error {
	return json.NewDecoder(r).Decode(v)
}
