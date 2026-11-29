//go:build e2e

// Package checks runs the common checks and the Ledger Relay checks (L1 to
// L9) against the stack. Run with `make check S=ledger-relay`.
// GWT_REPEAT=n repeats every scenario check n times (default 3).
package checks

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Izmno/groundwork-tests/harness/common"
	"github.com/Izmno/groundwork-tests/harness/compose"
	"github.com/Izmno/groundwork-tests/harness/report"
)

const (
	ledgerPW = "pg-s3cret-ledger-91f2"
	totalsPW = "pg-s3cret-totals-4b7d"
	natsTok  = "nats-tok-e8a1c3f09d"

	apiURL      = "http://localhost:18080"
	totalsURL   = "http://localhost:18081"
	combinedURL = "http://localhost:18082"
	apiAdmin    = "http://localhost:19090"
	relay1Admin = "http://localhost:19091"
	relay2Admin = "http://localhost:19092"
	totalsAdmin = "http://localhost:19093"
	combAdmin   = "http://localhost:19094"
	toxiURL     = "http://localhost:18474"
	adminDSN    = "postgres://postgres:postgres-admin@localhost:15432/%s?sslmode=disable"
)

var (
	scenarioDir, _ = filepath.Abs("..")
	repoRoot, _    = filepath.Abs("../../..")
	project        = compose.New(scenarioDir, "gwt-ledger-relay")
	rep            = report.New("ledger-relay")
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	if os.Getenv("GWT_KEEP") == "" {
		_ = project.Down(ctx)
	}
	rep.Groundwork = report.GroundworkFromGoMod(filepath.Join(scenarioDir, "go.mod"))
	code := m.Run()
	if path, err := rep.Write(repoRoot, scenarioDir); err == nil {
		println("report written to", path)
	}
	if os.Getenv("GWT_KEEP") == "" {
		_ = project.Down(ctx)
	}
	os.Exit(code)
}

func repeat() int {
	if n, err := strconv.Atoi(os.Getenv("GWT_REPEAT")); err == nil && n > 0 {
		return n
	}
	return 3
}

func bin(name string) string { return filepath.Join(scenarioDir, "bin", name) }

func cmdDir(name string) string { return filepath.Join(scenarioDir, "cmd", name) }

func targets() []common.Target {
	return []common.Target{
		{
			Service: "ledger-api",
			Prefix:  "LEDGER",
			Binary:  bin("ledger-api"),
			HostEnv: map[string]string{
				"LEDGER_DB_DSN":             "postgres://ledger:" + ledgerPW + "@127.0.0.1:1/ledger?sslmode=disable",
				"LEDGER_DB_CONNECT_TIMEOUT": "3s",
				"LEDGER_HTTP_ADDR":          "127.0.0.1:0",
				"LEDGER_ADMIN_ADDR":         "127.0.0.1:0",
			},
			RequiredVar:    "LEDGER_DB_DSN",
			Malformed:      map[string]string{"LEDGER_STOP_TIMEOUT": "soon", "LEDGER_DB_MAX_CONNS": "many"},
			TypoVar:        "LEDGER_IDEMPOTENCY_TTLL",
			AdminURL:       apiAdmin,
			LoadURL:        apiURL + "/cards/card-0001",
			Secrets:        []string{ledgerPW},
			ConfigMarkdown: filepath.Join(cmdDir("ledger-api"), "CONFIG.md"),
			ConfigDotEnv:   filepath.Join(cmdDir("ledger-api"), ".env.example"),
		},
		{
			Service: "relay-1",
			Prefix:  "RELAY",
			Binary:  bin("ledger-relay"),
			HostEnv: map[string]string{
				"RELAY_DB_DSN":             "postgres://ledger:" + ledgerPW + "@127.0.0.1:1/ledger?sslmode=disable",
				"RELAY_DB_CONNECT_TIMEOUT": "3s",
				"RELAY_BROKERS":            "127.0.0.1:1",
				"RELAY_BROKER_TOKEN":       natsTok,
				"RELAY_ADMIN_ADDR":         "127.0.0.1:0",
			},
			RequiredVar:    "RELAY_BROKERS",
			Malformed:      map[string]string{"RELAY_POLL_INTERVAL": "often", "RELAY_BATCH_SIZE": "big"},
			TypoVar:        "RELAY_BROKER",
			AdminURL:       relay1Admin,
			Secrets:        []string{ledgerPW, natsTok},
			ConfigMarkdown: filepath.Join(cmdDir("ledger-relay"), "CONFIG.md"),
			ConfigDotEnv:   filepath.Join(cmdDir("ledger-relay"), ".env.example"),
		},
		{
			Service: "totals-consumer",
			Prefix:  "TOTALS",
			Binary:  bin("totals-consumer"),
			HostEnv: map[string]string{
				"TOTALS_DB_DSN":             "postgres://totals:" + totalsPW + "@127.0.0.1:1/totals?sslmode=disable",
				"TOTALS_DB_CONNECT_TIMEOUT": "3s",
				"TOTALS_BROKERS":            "127.0.0.1:1",
				"TOTALS_BROKER_TOKEN":       natsTok,
				"TOTALS_HTTP_ADDR":          "127.0.0.1:0",
				"TOTALS_ADMIN_ADDR":         "127.0.0.1:0",
			},
			RequiredVar:    "TOTALS_DB_DSN",
			Malformed:      map[string]string{"TOTALS_ACK_WAIT": "a while", "TOTALS_FETCH_BATCH": "lots"},
			TypoVar:        "TOTALS_DURABEL",
			AdminURL:       totalsAdmin,
			LoadURL:        totalsURL + "/merchants/m-01/totals",
			Secrets:        []string{totalsPW, natsTok},
			ConfigMarkdown: filepath.Join(cmdDir("totals-consumer"), "CONFIG.md"),
			ConfigDotEnv:   filepath.Join(cmdDir("totals-consumer"), ".env.example"),
		},
	}
}

// TestCommon runs C1 to C13 against the API, one relay replica and the
// consumer. The rest of the stack keeps running while a target is tested.
func TestCommon(t *testing.T) {
	ctx := context.Background()
	if err := project.SetEnv(nil); err != nil {
		t.Fatal(err)
	}
	if err := project.Up(ctx); err != nil {
		t.Fatal(err)
	}
	s := &common.Suite{Project: project, Report: rep, Targets: targets()}
	s.RunAll(t)
}

func runs(t *testing.T, name string, fn func(t *testing.T, run string)) {
	n := repeat()
	for i := 1; i <= n; i++ {
		run := ""
		if n > 1 {
			run = fmt.Sprintf(" (run %d/%d)", i, n)
		}
		t.Run(fmt.Sprintf("%s/run%d", name, i), func(t *testing.T) { fn(t, run) })
	}
}

var _ = http.StatusOK
