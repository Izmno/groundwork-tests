// Command sseload runs a fleet of SSE clients (harness/load.StartSSE) in its
// own process. Checks start several of them when one process cannot hold
// enough sockets (the sandbox caps open files at 20,000 per process).
//
// It prints a JSON progress line every second and, on SIGTERM, SIGINT or
// stdin EOF, stops every client and prints a final JSON result line:
//
//	{"type":"progress","connected":1234}
//	{"type":"result","result":{...}}
package main

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Izmno/groundwork-tests/harness/load"
)

type line struct {
	Type      string          `json:"type"`
	Connected int64           `json:"connected,omitempty"`
	Result    *load.SSEResult `json:"result,omitempty"`
}

func main() {
	var cfg load.SSEConfig
	var matches string
	flag.StringVar(&cfg.URL, "url", "", "stream URL; {match} is replaced")
	flag.StringVar(&matches, "matches", "m1", "comma-separated matches, assigned round-robin")
	flag.IntVar(&cfg.Clients, "n", 100, "clients")
	flag.IntVar(&cfg.Ramp, "ramp", 2000, "new clients per second")
	flag.IntVar(&cfg.RcvBuf, "rcvbuf", 0, "SO_RCVBUF per socket (0 = default)")
	flag.IntVar(&cfg.ReadRate, "read-rate", 0, "bytes per second per client (0 = unlimited)")
	flag.DurationVar(&cfg.Retry, "retry", time.Second, "reconnect delay before a retry hint arrives")
	flag.BoolVar(&cfg.NoReconnect, "no-reconnect", false, "give up after the first stream")
	flag.Parse()
	cfg.Matches = strings.Split(matches, ",")

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		cancel()
	}()
	enc := json.NewEncoder(os.Stdout)
	f := load.StartSSE(context.Background(), cfg)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			res := f.Stop()
			_ = enc.Encode(line{Type: "result", Result: res})
			return
		case <-tick.C:
			_ = enc.Encode(line{Type: "progress", Connected: f.Connected()})
		}
	}
}
