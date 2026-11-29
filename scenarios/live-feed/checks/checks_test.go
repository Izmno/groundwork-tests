//go:build e2e

// Package checks runs the common checks against the Live Feed services and
// the scenario checks F1 to F6. Run with `make check S=live-feed`.
//
// Environment:
//
//	GWT_STREAMS  streams held by one gateway replica in F1/F2 (default 19000;
//	             the sandbox caps a process at 20,000 open files, so a
//	             replica cannot hold 20,000 streams plus its own sockets)
//	GWT_REPEAT   runs of each scenario check (default 1)
//	GWT_KEEP     keep the stack after the run
package checks

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Izmno/groundwork-tests/harness/common"
	"github.com/Izmno/groundwork-tests/harness/compose"
	"github.com/Izmno/groundwork-tests/harness/load"
	"github.com/Izmno/groundwork-tests/harness/report"
)

const (
	scorerToken  = "tok-scorer-1-9d2f6a"
	scorer2Token = "tok-scorer-2-41be07"
	redisPW      = "redis-pw-7c41e2b9"
	pgPW         = "pg-pw-83a1f5c2"

	lbURL        = "http://172.29.0.10"
	gw1URL       = "http://172.29.0.21:8080"
	gw2URL       = "http://172.29.0.22:8080"
	publisherAPI = "http://localhost:18081"
	pubAdmin     = "http://localhost:19091"
	gw1Admin     = "http://localhost:19092"
	gw2Admin     = "http://localhost:19093"
	toxiURL      = "http://localhost:18474"
)

var (
	scenarioDir, _ = filepath.Abs("..")
	repoRoot, _    = filepath.Abs("../../..")
	project        = compose.New(scenarioDir, "gwt-live-feed")
	rep            = report.New("live-feed")
	sseloadBin     string
)

func envInt(name string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(name)); err == nil && v > 0 {
		return v
	}
	return def
}

func TestMain(m *testing.M) {
	ctx := context.Background()
	rep.Groundwork = report.GroundworkFromGoMod(filepath.Join(scenarioDir, "go.mod"))
	bin, err := load.BuildSSELoad(ctx, filepath.Join(repoRoot, "harness"), filepath.Join(scenarioDir, "bin"))
	if err != nil {
		println(err.Error())
		os.Exit(2)
	}
	sseloadBin = bin
	// Tens of thousands of short-lived client sockets: let TIME_WAIT ports
	// be reused and widen the ephemeral range. Best effort (needs root).
	_ = os.WriteFile("/proc/sys/net/ipv4/tcp_tw_reuse", []byte("1"), 0o644)
	_ = os.WriteFile("/proc/sys/net/ipv4/ip_local_port_range", []byte("20000 65000"), 0o644)
	code := m.Run()
	if path, err := rep.Write(repoRoot, scenarioDir); err == nil {
		println("report written to", path)
	}
	if os.Getenv("GWT_KEEP") == "" {
		_ = project.Down(ctx)
	}
	os.Exit(code)
}

func publisherTarget() common.Target {
	return common.Target{
		Service: "publisher",
		Prefix:  "PUBLISHER",
		Binary:  filepath.Join(scenarioDir, "bin", "feed-publisher"),
		HostEnv: map[string]string{
			"PUBLISHER_DATABASE_URL":   "postgres://feed:" + pgPW + "@127.0.0.1:1/feed?sslmode=disable",
			"PUBLISHER_REDIS_ADDR":     "127.0.0.1:1",
			"PUBLISHER_REDIS_PASSWORD": redisPW,
			"PUBLISHER_TOKENS":         "scorer-1:" + scorerToken + ",scorer-2:" + scorer2Token,
			"PUBLISHER_HTTP_ADDR":      "127.0.0.1:0",
			"PUBLISHER_ADMIN_ADDR":     "127.0.0.1:0",
		},
		RequiredVar:    "PUBLISHER_REDIS_ADDR",
		Malformed:      map[string]string{"PUBLISHER_STOP_TIMEOUT": "soon", "PUBLISHER_STREAM_LENGTH": "lots"},
		TypoVar:        "PUBLISHER_REDIS_ADR",
		AdminURL:       pubAdmin,
		LoadURL:        publisherAPI + "/matches/load",
		LoadHeader:     http.Header{"Authorization": {"Bearer " + scorerToken}},
		Secrets:        []string{scorerToken, scorer2Token, redisPW, pgPW},
		ConfigMarkdown: filepath.Join(scenarioDir, "cmd", "feed-publisher", "CONFIG.md"),
		ConfigDotEnv:   filepath.Join(scenarioDir, "cmd", "feed-publisher", ".env.example"),
	}
}

func gatewayTarget() common.Target {
	return common.Target{
		Service: "gateway-1",
		Prefix:  "GATEWAY",
		Binary:  filepath.Join(scenarioDir, "bin", "feed-gateway"),
		HostEnv: map[string]string{
			"GATEWAY_REDIS_ADDR":     "127.0.0.1:1",
			"GATEWAY_REDIS_PASSWORD": redisPW,
			"GATEWAY_HTTP_ADDR":      "127.0.0.1:0",
			"GATEWAY_ADMIN_ADDR":     "127.0.0.1:0",
		},
		RequiredVar:    "GATEWAY_REDIS_ADDR",
		Malformed:      map[string]string{"GATEWAY_HEARTBEAT": "often", "GATEWAY_MAX_CONNS": "many"},
		TypoVar:        "GATEWAY_HEARTBEATS",
		AdminURL:       gw1Admin,
		LoadURL:        "http://localhost:18082/matches/load/latest",
		Secrets:        []string{redisPW},
		ConfigMarkdown: filepath.Join(scenarioDir, "cmd", "feed-gateway", "CONFIG.md"),
		ConfigDotEnv:   filepath.Join(scenarioDir, "cmd", "feed-gateway", ".env.example"),
	}
}

func TestCommon(t *testing.T) {
	s := &common.Suite{Project: project, Report: rep, Targets: []common.Target{publisherTarget(), gatewayTarget()}}
	s.RunAll(t)
}
