// Package compose drives `docker compose` for one scenario directory.
package compose

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Project is a docker compose project rooted at Dir.
type Project struct {
	Dir  string // directory holding docker-compose.yml
	Name string // compose project name
	// Files are the compose files, relative to Dir. Default docker-compose.yml.
	Files []string

	override string
}

// New returns a project for dir with the given project name.
func New(dir, name string) *Project {
	abs, err := filepath.Abs(dir)
	if err == nil {
		dir = abs
	}
	return &Project{Dir: dir, Name: name, Files: []string{"docker-compose.yml"}}
}

func (p *Project) args(extra ...string) []string {
	a := []string{"compose", "-p", p.Name}
	for _, f := range p.Files {
		a = append(a, "-f", f)
	}
	if p.override != "" {
		a = append(a, "-f", p.override)
	}
	return append(a, extra...)
}

// Run runs a docker compose subcommand and returns combined output.
func (p *Project) Run(ctx context.Context, extra ...string) (string, error) {
	return p.docker(ctx, p.args(extra...)...)
}

func (p *Project) docker(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Dir = p.Dir
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	if err != nil {
		return out.String(), fmt.Errorf("docker %s: %w\n%s", strings.Join(args, " "), err, out.String())
	}
	return out.String(), nil
}

// SetEnv writes an override file that adds environment variables per
// service. Later calls replace earlier overrides. Pass nil to clear.
func (p *Project) SetEnv(env map[string]map[string]string) error {
	if p.override != "" {
		_ = os.Remove(filepath.Join(p.Dir, p.override))
		p.override = ""
	}
	if len(env) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString("services:\n")
	svcs := make([]string, 0, len(env))
	for s := range env {
		svcs = append(svcs, s)
	}
	sort.Strings(svcs)
	for _, s := range svcs {
		fmt.Fprintf(&b, "  %s:\n    environment:\n", s)
		keys := make([]string, 0, len(env[s]))
		for k := range env[s] {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&b, "      %s: %s\n", k, strconv.Quote(env[s][k]))
		}
	}
	name := ".override." + p.Name + ".yml"
	if err := os.WriteFile(filepath.Join(p.Dir, name), []byte(b.String()), 0o644); err != nil {
		return err
	}
	p.override = name
	return nil
}

// Up starts every service, recreating the listed ones so new env applies.
func (p *Project) Up(ctx context.Context, recreate ...string) error {
	if _, err := p.Run(ctx, "up", "-d", "--build", "--remove-orphans"); err != nil {
		return err
	}
	if len(recreate) > 0 {
		args := append([]string{"up", "-d", "--force-recreate", "--no-deps"}, recreate...)
		if _, err := p.Run(ctx, args...); err != nil {
			return err
		}
	}
	return nil
}

// Down removes the project, its volumes and the override file.
func (p *Project) Down(ctx context.Context) error {
	_, err := p.Run(ctx, "down", "-v", "--remove-orphans", "-t", "1")
	_ = p.SetEnv(nil)
	return err
}

// Kill sends sig (e.g. "TERM", "INT", "KILL") to a service.
func (p *Project) Kill(ctx context.Context, service, sig string) error {
	_, err := p.Run(ctx, "kill", "-s", sig, service)
	return err
}

// Pause freezes a service without closing its sockets.
func (p *Project) Pause(ctx context.Context, service string) error {
	_, err := p.Run(ctx, "pause", service)
	return err
}

// Unpause resumes a paused service.
func (p *Project) Unpause(ctx context.Context, service string) error {
	_, err := p.Run(ctx, "unpause", service)
	return err
}

// Stop stops a service with docker's own timeout (the stop_grace_period).
func (p *Project) Stop(ctx context.Context, service string) error {
	_, err := p.Run(ctx, "stop", service)
	return err
}

// Container returns the container ID of a service, including stopped ones.
func (p *Project) Container(ctx context.Context, service string) (string, error) {
	out, err := p.Run(ctx, "ps", "-a", "-q", service)
	if err != nil {
		return "", err
	}
	id := strings.TrimSpace(out)
	if id == "" {
		return "", fmt.Errorf("no container for service %s", service)
	}
	return strings.Fields(id)[0], nil
}

// State is a container's run state.
type State struct {
	Running  bool
	ExitCode int
	OOM      bool
}

// Inspect returns the container state of a service.
func (p *Project) Inspect(ctx context.Context, service string) (State, error) {
	id, err := p.Container(ctx, service)
	if err != nil {
		return State{}, err
	}
	out, err := p.docker(ctx, "inspect", "-f", "{{.State.Running}} {{.State.ExitCode}} {{.State.OOMKilled}}", id)
	if err != nil {
		return State{}, err
	}
	f := strings.Fields(out)
	if len(f) != 3 {
		return State{}, fmt.Errorf("unexpected inspect output %q", out)
	}
	code, _ := strconv.Atoi(f[1])
	return State{Running: f[0] == "true", ExitCode: code, OOM: f[2] == "true"}, nil
}

// WaitExit polls until the service's container stops or timeout passes.
// It returns the state and how long it took.
func (p *Project) WaitExit(ctx context.Context, service string, timeout time.Duration) (State, time.Duration, error) {
	start := time.Now()
	deadline := start.Add(timeout)
	for {
		st, err := p.Inspect(ctx, service)
		if err != nil {
			return st, time.Since(start), err
		}
		if !st.Running {
			return st, time.Since(start), nil
		}
		if time.Now().After(deadline) {
			return st, time.Since(start), fmt.Errorf("%s still running after %s", service, timeout)
		}
		select {
		case <-ctx.Done():
			return st, time.Since(start), ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// Logs returns the raw stdout+stderr of a service since the container was
// created, without prefixes.
func (p *Project) Logs(ctx context.Context, service string) (string, error) {
	id, err := p.Container(ctx, service)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "docker", "logs", id)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("docker logs: %w", err)
	}
	return out.String(), nil
}

// Disconnect removes a service's container from a compose network.
func (p *Project) Disconnect(ctx context.Context, network, service string) error {
	id, err := p.Container(ctx, service)
	if err != nil {
		return err
	}
	_, err = p.docker(ctx, "network", "disconnect", p.Name+"_"+network, id)
	return err
}

// Connect re-attaches a service's container to a compose network.
func (p *Project) Connect(ctx context.Context, network, service string) error {
	id, err := p.Container(ctx, service)
	if err != nil {
		return err
	}
	_, err = p.docker(ctx, "network", "connect", p.Name+"_"+network, id)
	return err
}
