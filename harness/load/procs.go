package load

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// BuildSSELoad builds the sseload command into dir and returns its path.
// harnessDir is the harness module directory.
func BuildSSELoad(ctx context.Context, harnessDir, dir string) (string, error) {
	out := dir + "/sseload"
	cmd := exec.CommandContext(ctx, "go", "build", "-o", out, "./cmd/sseload")
	cmd.Dir = harnessDir
	if b, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("build sseload: %w\n%s", err, b)
	}
	return out, nil
}

// SSEProcs is a fleet of SSE clients split over several sseload processes.
type SSEProcs struct {
	procs     []*sseProc
	connected []atomic.Int64
}

type sseProc struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	result chan *SSEResult
	errOut strings.Builder
}

// StartSSEProcs runs cfg.Clients clients in shards of at most perProc
// clients each, using the sseload binary at bin.
func StartSSEProcs(ctx context.Context, bin string, cfg SSEConfig, perProc int) (*SSEProcs, error) {
	if perProc <= 0 {
		perProc = 9000
	}
	if cfg.Ramp <= 0 {
		cfg.Ramp = 2000
	}
	if cfg.Retry <= 0 {
		cfg.Retry = time.Second
	}
	n := (cfg.Clients + perProc - 1) / perProc
	p := &SSEProcs{connected: make([]atomic.Int64, n)}
	left := cfg.Clients
	for i := 0; i < n; i++ {
		shard := min(perProc, left)
		left -= shard
		args := []string{
			"-url", cfg.URL, "-matches", strings.Join(cfg.Matches, ","),
			"-n", strconv.Itoa(shard), "-ramp", strconv.Itoa(max(1, cfg.Ramp/n)),
			"-rcvbuf", strconv.Itoa(cfg.RcvBuf), "-read-rate", strconv.Itoa(cfg.ReadRate),
			"-retry", cfg.Retry.String(),
		}
		if cfg.NoReconnect {
			args = append(args, "-no-reconnect")
		}
		cmd := exec.Command(bin, args...)
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		sp := &sseProc{cmd: cmd, stdin: stdin, result: make(chan *SSEResult, 1)}
		cmd.Stderr = &sp.errOut
		if err := cmd.Start(); err != nil {
			p.Stop()
			return nil, err
		}
		go func(i int) {
			sc := bufio.NewScanner(stdout)
			sc.Buffer(make([]byte, 1<<20), 64<<20)
			var got *SSEResult
			for sc.Scan() {
				var l struct {
					Type      string     `json:"type"`
					Connected int64      `json:"connected"`
					Result    *SSEResult `json:"result"`
				}
				if json.Unmarshal(sc.Bytes(), &l) != nil {
					continue
				}
				switch l.Type {
				case "progress":
					p.connected[i].Store(l.Connected)
				case "result":
					got = l.Result
				}
			}
			sp.result <- got
		}(i)
		p.procs = append(p.procs, sp)
	}
	return p, nil
}

// Connected is the number of open streams at the last progress report.
func (p *SSEProcs) Connected() int64 {
	var n int64
	for i := range p.connected {
		n += p.connected[i].Load()
	}
	return n
}

// WaitConnected waits until at least n streams are open.
func (p *SSEProcs) WaitConnected(ctx context.Context, n int64, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for p.Connected() < n {
		if time.Now().After(deadline) {
			return fmt.Errorf("only %d of %d streams open after %s", p.Connected(), n, timeout)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	return nil
}

// Stop ends every process and merges their results.
func (p *SSEProcs) Stop() (*SSEResult, error) {
	var wg sync.WaitGroup
	res := newSSEResult()
	var mu sync.Mutex
	var errs []string
	for _, sp := range p.procs {
		wg.Add(1)
		go func(sp *sseProc) {
			defer wg.Done()
			_ = sp.stdin.Close()
			var r *SSEResult
			select {
			case r = <-sp.result:
			case <-time.After(60 * time.Second):
				_ = sp.cmd.Process.Kill()
			}
			_ = sp.cmd.Wait()
			mu.Lock()
			defer mu.Unlock()
			if r == nil {
				errs = append(errs, "sseload produced no result: "+sp.errOut.String())
				return
			}
			res.Merge(r)
		}(sp)
	}
	wg.Wait()
	if len(errs) > 0 {
		return res, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return res, nil
}
